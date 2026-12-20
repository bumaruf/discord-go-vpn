package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
)

func TestTheLoginQRIsAskedWithThisPCsSession(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/auth/login-qr" || r.Header.Get("Authorization") != "Bearer gvs_pc" {
			t.Errorf("request = %s %s with %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		fmt.Fprint(w, `{"code":"bG9naW4tcXI","expires_at":"2026-12-18T18:02:00Z"}`)
	}))
	defer srv.Close()
	app, _, _ := newApp(t, Settings{})
	app.mu.Lock()
	app.loggedIn, app.session = true, apiclient.Session{Server: srv.URL, Token: "gvs_pc"}
	app.mu.Unlock()

	qr, err := app.CreateLoginQR()
	if err != nil || qr != (apiclient.LoginQR{Code: "bG9naW4tcXI", ExpiresAt: "2026-12-18T18:02:00Z"}) {
		t.Fatalf("CreateLoginQR = %+v, %v", qr, err)
	}
}

func TestASessionTheServerDroppedGetsNoLoginQR(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "sessão expirada; entre de novo", http.StatusUnauthorized)
	}))
	defer srv.Close()
	app, _, _ := newApp(t, Settings{})
	sess := apiclient.Session{Server: srv.URL, Token: "gvs_old"}
	if err := apiclient.SaveSession(sess); err != nil {
		t.Fatal(err)
	}
	app.mu.Lock()
	app.loggedIn, app.session = true, sess
	app.mu.Unlock()

	if _, err := app.CreateLoginQR(); err == nil || err.Error() != "sessão expirada; entre de novo" {
		t.Fatalf("err = %v", err)
	}
	if app.State().LoggedIn {
		t.Fatal("still signed in")
	}
}
