package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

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

func signedVisitor(t *testing.T, path string, body any, addr, signature string) *http.Request {
	req := postRequest(t, path, body)
	req.RemoteAddr = "127.0.0.1:4000"
	req.Header.Set("X-Forwarded-For", "104.16.0.1") // the Worker's address, the same for everyone
	req.Header.Set(visitorAddrHeader, addr)
	req.Header.Set(visitorSignatureHeader, signature)
	return req
}

// The panel calls the login routes from its Worker, so every visitor arrives from Cloudflare's
// address; the address the panel signs is the one counted.
func TestTheLimitsCountThePanelsVisitor(t *testing.T) {
	var fixture struct{ Secret, Addr, Signature string }
	if err := json.Unmarshal(contracttest.Read(t, "visitor-signature.json"), &fixture); err != nil {
		t.Fatal(err)
	}
	as := newAccountServer(t)
	as.config.PanelSecret = fixture.Secret

	for range maxFailures {
		as.serve(signedVisitor(t, "/v2/auth/link", linkRequest{Token: "unknown"}, fixture.Addr, fixture.Signature))
	}
	if rec := as.serve(signedVisitor(t, "/v2/auth/link", linkRequest{Token: "unknown"}, fixture.Addr, fixture.Signature)); rec.Code != http.StatusTooManyRequests {
		t.Errorf("the guessing visitor = %d, want 429", rec.Code)
	}
	other := signedVisitor(t, "/v2/auth/link", linkRequest{Token: "unknown"}, "198.51.100.7", visitorSignature(fixture.Secret, "198.51.100.7"))
	if rec := as.serve(other); rec.Code == http.StatusTooManyRequests {
		t.Error("another visitor through the same Worker was blocked")
	}
	forged := signedVisitor(t, "/v2/auth/link", linkRequest{Token: "unknown"}, "192.0.2.50", "forged")
	if got := as.visitorAddr(forged); got != "104.16.0.1" {
		t.Errorf("a forged signature counted as %q, want the request's own address", got)
	}
}
