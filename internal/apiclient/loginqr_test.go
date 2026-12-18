package apiclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
)

func TestCreateLoginQRSendsTheSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/auth/login-qr" || r.Header.Get("Authorization") != "Bearer gvs_pc" {
			t.Errorf("request = %s %s with %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		fmt.Fprint(w, `{"code":"c0de","expires_at":"2026-12-18T18:02:00Z"}`)
	}))
	defer srv.Close()

	qr, err := (&Client{Server: srv.URL, Session: "gvs_pc"}).CreateLoginQR(context.Background())
	if err != nil || qr != (LoginQR{Code: "c0de", ExpiresAt: "2026-12-18T18:02:00Z"}) {
		t.Fatalf("CreateLoginQR = %+v, %v", qr, err)
	}
}

func TestRedeemLoginQRReturnsTheNewSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/v2/auth/login-qr/redeem" || r.Header.Get("Authorization") != "" || body["code"] != "c0de" || body["device_name"] != "Pixel 8" {
			t.Errorf("request = %s with %q and %v", r.URL.Path, r.Header.Get("Authorization"), body)
		}
		fmt.Fprint(w, `{"status":"approved","session_token":"gvs_phone","account":{"id":"a1","email":"a@b.c","nickname":"bia","role":"user"}}`)
	}))
	defer srv.Close()

	token, acc, err := (&Client{Server: srv.URL}).RedeemLoginQR(context.Background(), "c0de", "Pixel 8")
	if err != nil || token != "gvs_phone" || acc.Nickname != "bia" {
		t.Fatalf("RedeemLoginQR = %q, %+v, %v", token, acc, err)
	}
}

func TestRedeemLoginQRKeepsTheServersRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "este QR de entrada venceu ou já foi usado; mostre outro no PC", http.StatusGone)
	}))
	defer srv.Close()

	_, _, err := (&Client{Server: srv.URL}).RedeemLoginQR(context.Background(), "used", "Pixel 8")
	if !IsGone(err) || err.Error() != "este QR de entrada venceu ou já foi usado; mostre outro no PC" {
		t.Fatalf("RedeemLoginQR of a used QR = %v", err)
	}
}

func TestParseLoginLink(t *testing.T) {
	def, _ := BaseURL("")
	cases := map[string]struct {
		server, code string
		ok           bool
	}{
		"shade://login?server=vpn-api.example.com&code=c0de":       {"https://vpn-api.example.com", "c0de", true},
		"shade://login?server=VPN-API.Example.com:8443&code=c0de":  {"https://vpn-api.example.com:8443", "c0de", true},
		" shade://login?code=c0de ":                                {def, "c0de", true},
		"shade://login?server=vpn-api.example.com":                 {ok: false},
		"shade://login?server=ftp://vpn-api.example.com&code=c0de": {ok: false},
		"shade://room/K7Q4MX?server=vpn-api.example.com":           {ok: false},
		"govpn://login?server=vpn-api.example.com&code=c0de":       {ok: false},
		"https://vpn-api.example.com/login?code=c0de":              {ok: false},
		"qualquer texto": {ok: false},
		"shade://login/extra?server=vpn-api.example.com&code=c0de": {ok: false},
	}
	for raw, want := range cases {
		server, code, ok := ParseLoginLink(raw)
		if ok != want.ok || server != want.server || code != want.code {
			t.Errorf("ParseLoginLink(%q) = %q, %q, %v; want %q, %q, %v", raw, server, code, ok, want.server, want.code, want.ok)
		}
	}
}

// The desktop app builds these links (cmd/shade-app/frontend/src/login.ts) from State.Server.
func TestLoginLinksTheAppBuildsParse(t *testing.T) {
	var cases []struct{ Server, Code, Link string }
	if err := json.Unmarshal(contracttest.Read(t, "login-qr-link.json"), &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if server, code, ok := ParseLoginLink(c.Link); !ok || server != c.Server || code != c.Code {
			t.Errorf("ParseLoginLink(%q) = %q, %q, %v; want %q, %q", c.Link, server, code, ok, c.Server, c.Code)
		}
	}
}
