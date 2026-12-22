//go:build linux

package mobile

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
)

func TestParseLoginLink(t *testing.T) {
	link, err := ParseLoginLink("shade://login?server=vpn-api.example.com&code=c0de")
	if err != nil || link.Server != "https://vpn-api.example.com" || link.Code != "c0de" {
		t.Fatalf("ParseLoginLink = %+v, %v", link, err)
	}
	if _, err := ParseLoginLink("shade://room/K7Q4MX"); err == nil || err.Error() != "este QR não é um QR de entrada do Shade" {
		t.Errorf("ParseLoginLink of a room link = %v, want the Portuguese refusal", err)
	}
}

func TestALoginLinkNamesItsServerForTheConfirmation(t *testing.T) {
	link, err := ParseLoginLink("shade://login?server=vpn.exemplo.com%3A8443&code=c0de")
	if err != nil || link.Host != "vpn.exemplo.com:8443" {
		t.Fatalf("ParseLoginLink = %+v, %v; want Host vpn.exemplo.com:8443", link, err)
	}
}

func TestAnOpenedLoginLinkNeedsHTTPS(t *testing.T) {
	plain := "shade://login?server=http%3A%2F%2F10.0.0.1%3A8080&code=c0de"
	if _, err := ParseLoginLink(plain); err != nil {
		t.Errorf("ParseLoginLink of an http server = %v, want it read", err)
	}
	if _, err := ParseOpenedLoginLink(plain); err == nil || err.Error() != "este link de entrada não usa HTTPS; para entrar nesse servidor, leia o QR pelo botão Ler QR do PC" {
		t.Errorf("ParseOpenedLoginLink of an http server = %v, want the Portuguese refusal", err)
	}
	link, err := ParseOpenedLoginLink("shade://login?server=vpn-api.example.com&code=c0de")
	if err != nil || link.Server != "https://vpn-api.example.com" || link.Code != "c0de" || link.Host != "vpn-api.example.com" {
		t.Errorf("ParseOpenedLoginLink of an https server = %+v, %v", link, err)
	}
	if _, err := ParseOpenedLoginLink("shade://room/K7Q4MX"); err == nil || err.Error() != "este QR não é um QR de entrada do Shade" {
		t.Errorf("ParseOpenedLoginLink of a room link = %v, want the Portuguese refusal", err)
	}
}

func TestRedeemLoginQRSavesTheSession(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["code"] != "c0de" || body["device_name"] != "Pixel 8" {
			t.Errorf("redeem body = %v", body)
		}
		fmt.Fprint(w, `{"status":"approved","session_token":"gvs_phone","account":{"id":"a1","email":"bia@exemplo.com","nickname":"bia","role":"user"}}`)
	}))
	defer srv.Close()

	if err := RedeemLoginQR(srv.URL, "c0de", "Pixel 8"); err != nil {
		t.Fatalf("RedeemLoginQR: %v", err)
	}
	sess, ok := apiclient.LoadSession()
	if !ok || sess.Server != srv.URL || sess.Token != "gvs_phone" || sess.Account.Nickname != "bia" {
		t.Errorf("saved session = %+v, %v", sess, ok)
	}
}

func TestRedeemLoginQRSaysWhyItWasRefused(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "este QR de entrada venceu ou já foi usado; mostre outro no PC", http.StatusGone)
	}))
	defer srv.Close()

	err := RedeemLoginQR(srv.URL, "used", "Pixel 8")
	if err == nil || err.Error() != "este QR de entrada venceu ou já foi usado; mostre outro no PC" {
		t.Errorf("err = %v, want the server's reason", err)
	}
	if _, ok := apiclient.LoadSession(); ok {
		t.Error("a refused QR saved a session")
	}
}

// What the app does with a QR it read or a shade://login link it was opened with.
func TestALoginLinkSignsInOnTheServerItCarries(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/auth/login-qr/redeem" {
			t.Errorf("path = %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"status":"approved","session_token":"gvs_phone","account":{"id":"a1","email":"bia@exemplo.com","nickname":"bia","role":"user"}}`)
	}))
	defer srv.Close()

	link, err := ParseLoginLink("shade://login?server=" + url.QueryEscape(srv.URL) + "&code=c0de")
	if err != nil {
		t.Fatalf("ParseLoginLink: %v", err)
	}
	if err := RedeemLoginQR(link.Server, link.Code, "Pixel 8"); err != nil {
		t.Fatalf("RedeemLoginQR: %v", err)
	}
	if sess, ok := apiclient.LoadSession(); !ok || sess.Server != srv.URL {
		t.Errorf("saved session = %+v, %v; want one on %s", sess, ok, srv.URL)
	}
}

func TestRefreshAccountTakesANewNickname(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	nickname := `{"id":"a1","email":"bia@exemplo.com","nickname":"Bia Souza","role":"user"}`
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/me" || r.Header.Get("Authorization") != "Bearer gvs_phone" {
			t.Errorf("%s with %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.WriteHeader(status)
		fmt.Fprint(w, nickname)
	}))
	defer srv.Close()
	RefreshAccount()
	if AccountJSON() != "" {
		t.Error("signed in from nowhere")
	}
	if err := apiclient.SaveSession(apiclient.Session{Server: srv.URL, Token: "gvs_phone", Account: apiclient.Account{ID: "a1", Nickname: "bia"}}); err != nil {
		t.Fatal(err)
	}
	RefreshAccount()
	status = http.StatusServiceUnavailable
	RefreshAccount()
	if sess, _ := apiclient.LoadSession(); sess.Account.Nickname != "Bia Souza" || sess.Token != "gvs_phone" {
		t.Errorf("saved session = %+v", sess)
	}
}
