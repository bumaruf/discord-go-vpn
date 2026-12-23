package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
)

// Wrong room codes are someone's typos; they must not lock that address out of its own tunnel.
func TestWrongRoomCodesLeaveTheTunnelAlone(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")

	for i := range maxFailures {
		as.serve(as.authed(t, http.MethodGet, fmt.Sprintf("/v2/room-codes/WRONG%d", i), token, nil))
	}
	if rec := as.serve(as.authed(t, http.MethodGet, "/v2/room-codes/WRONG", token, nil)); rec.Code != http.StatusTooManyRequests {
		t.Errorf("one more wrong code = %d, want 429", rec.Code)
	}
	if rec := as.serve(as.authed(t, http.MethodGet, "/v2/me", token, nil)); rec.Code != http.StatusOK {
		t.Errorf("the account after wrong room codes = %d %q, want 200", rec.Code, rec.Body.String())
	}
	assertStatus(t, as.post(t, "/lease", acquireRequest{Token: testToken, PubKey: testPublicKey(1)}), http.StatusOK)
	if rec := as.post(t, "/v2/auth/link", linkRequest{Token: "unknown"}); rec.Code == http.StatusTooManyRequests {
		t.Error("wrong room codes blocked the login links")
	}
}

// A new address is cheap, an account isn't: the guesses count against both.
func TestRoomCodeGuessesFollowTheAccount(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")
	guess := func(i int) int {
		req := as.authed(t, http.MethodPost, "/v2/rooms/join", token, joinRoomRequest{Code: fmt.Sprintf("WRONG%d", i)})
		req.RemoteAddr = fmt.Sprintf("203.0.113.%d:4000", i+1)
		return as.serve(req).Code
	}
	for i := range maxFailures {
		if code := guess(i); code != http.StatusNotFound {
			t.Fatalf("guess %d = %d, want 404", i, code)
		}
	}
	if code := guess(maxFailures); code != http.StatusTooManyRequests {
		t.Errorf("a guess from yet another address = %d, want 429", code)
	}
}

func TestAnIPv6VisitorIsItsNetwork(t *testing.T) {
	as := newAccountServer(t)
	unlock := func(addr string) int {
		req := postRequest(t, "/v2/auth/link", linkRequest{Token: "unknown"})
		req.RemoteAddr = "[" + addr + "]:4000"
		return as.serve(req).Code
	}
	for i := range maxFailures {
		unlock(fmt.Sprintf("2001:db8:0:1::%x", i+1))
	}
	if code := unlock("2001:db8:0:1:ffff::1"); code != http.StatusTooManyRequests {
		t.Errorf("another address of the same /64 = %d, want 429", code)
	}
	if code := unlock("2001:db8:0:2::1"); code == http.StatusTooManyRequests {
		t.Error("another network was blocked")
	}
}

type visitorFixture struct {
	Secret, Addr, Signature string
	Exp                     int64
	AddrHeader              string `json:"addr_header"`
	SignatureHeader         string `json:"signature_header"`
}

func readVisitorFixture(t *testing.T) visitorFixture {
	var f visitorFixture
	if err := json.Unmarshal(contracttest.Read(t, "visitor-signature.json"), &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestVisitorSignatureMatchesThePanel(t *testing.T) {
	f := readVisitorFixture(t)
	if got := visitorSignature(f.Secret, f.Addr, f.Exp); got != f.Signature {
		t.Errorf("visitorSignature = %q, want the fixture's %q", got, f.Signature)
	}
	if f.AddrHeader != visitorAddrHeader || f.SignatureHeader != visitorSignatureHeader {
		t.Errorf("headers %q, %q; want the fixture's %q, %q", visitorAddrHeader, visitorSignatureHeader, f.AddrHeader, f.SignatureHeader)
	}
}

// fromWorker is a request the panel sends for visitor addr, through Caddy from the Worker.
func (as *accountServer) fromWorker(req *http.Request, addr string) *http.Request {
	req.RemoteAddr = "127.0.0.1:4000"
	req.Header.Set("X-Forwarded-For", "104.16.0.1") // the Worker's address, the same for everyone
	req.Header.Set(visitorAddrHeader, addr)
	req.Header.Set(visitorSignatureHeader, visitorSignature(as.config.PanelSecret, addr, as.clock.now().Add(time.Minute).Unix()))
	return req
}

// The panel calls the login routes from its Worker, so every visitor arrives from Cloudflare's
// address; the address the panel signs is the one counted.
func TestTheLimitsCountThePanelsVisitor(t *testing.T) {
	const guesser, other = "203.0.113.9", "198.51.100.7"
	type route struct {
		name    string
		limit   int
		request func(as *accountServer) *http.Request
	}
	routes := []route{
		{"login links", maxFailures, func(as *accountServer) *http.Request {
			return postRequest(t, "/v2/auth/link", linkRequest{Token: "unknown"})
		}},
		{"account sessions", maxFailures, func(as *accountServer) *http.Request {
			return as.authed(t, http.MethodPost, "/v2/auth/logout", "gvs_unknown", nil)
		}},
		{"login QRs", maxFailures, func(as *accountServer) *http.Request {
			return postRequest(t, "/v2/auth/login-qr/redeem", loginQRRedeemRequest{Code: "unknown"})
		}},
		{"invite tokens", maxFailures, func(as *accountServer) *http.Request {
			return postRequest(t, "/v2/auth/pass", invitePassRequest{Token: "vpn_unknown", Email: "bia@exemplo.com"})
		}},
		{"logins", loginsPerAddress, func(as *accountServer) *http.Request {
			return postRequest(t, "/v2/auth/login", loginRequest{Email: fmt.Sprintf("p%d@exemplo.com", time.Now().UnixNano())})
		}},
	}
	for _, rt := range routes {
		t.Run(rt.name, func(t *testing.T) {
			as := newAccountServer(t)
			as.config.PanelSecret = "panel-secret-for-tests"
			for range rt.limit {
				as.serve(as.fromWorker(rt.request(as), guesser))
			}
			if rec := as.serve(as.fromWorker(rt.request(as), guesser)); rec.Code != http.StatusTooManyRequests {
				t.Errorf("the guessing visitor = %d, want 429", rec.Code)
			}
			if rec := as.serve(as.fromWorker(rt.request(as), other)); rec.Code == http.StatusTooManyRequests {
				t.Error("another visitor through the same Worker was blocked")
			}
		})
	}
}

func TestAnUnverifiedVisitorCountsAsTheRequest(t *testing.T) {
	as := newAccountServer(t)
	as.config.PanelSecret = "panel-secret-for-tests"
	signed := func(signature string) *http.Request {
		req := as.fromWorker(postRequest(t, "/v2/auth/link", linkRequest{Token: "x"}), "192.0.2.50")
		if signature != "" {
			req.Header.Set(visitorSignatureHeader, signature)
		}
		return req
	}
	expired := visitorSignature(as.config.PanelSecret, "192.0.2.50", as.clock.now().Add(-time.Second).Unix())
	farAhead := visitorSignature(as.config.PanelSecret, "192.0.2.50", as.clock.now().Add(time.Hour).Unix())
	for name, sig := range map[string]string{"forged": "1.forged", "expired": expired, "too far ahead": farAhead} {
		if got := as.visitorAddr(signed(sig)); got != "104.16.0.1" {
			t.Errorf("%s signature counted as %q, want the request's own address", name, got)
		}
	}
	if got := as.visitorAddr(signed("")); got != "192.0.2.50" {
		t.Errorf("a valid signature counted as %q, want the visitor", got)
	}
}
