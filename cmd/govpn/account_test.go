package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
)

// The service runs the rooms with a borrowed session; logging out revokes it, so the rooms go
// down with it instead of failing at the next renewal.
func TestLogoutTakesTheServicesRoomsDown(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	if err := apiclient.SaveSession(apiclient.Session{Server: srv.URL, Token: "gvs_test"}); err != nil {
		t.Fatal(err)
	}
	ours, theirs := net.Pipe()
	defer theirs.Close()
	dialService = func() (*control.Conn, error) { return control.NewConn(ours), nil }
	t.Cleanup(func() { dialService = control.Dial })
	received := make(chan control.Request, 1)
	go func() {
		var req control.Request
		if control.NewConn(theirs).Receive(&req) == nil {
			received <- req
		}
	}()

	if code := runLogout(nil); code != 0 {
		t.Fatalf("runLogout = %d", code)
	}
	select {
	case req := <-received:
		if req.Op != control.OpRoomsDown {
			t.Errorf("the service got %q, want rooms down", req.Op)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("logout never told the service")
	}
	if _, ok := apiclient.LoadSession(); ok {
		t.Error("the session is still saved")
	}
}
