//go:build linux && !android

package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/user"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/profile/profiletest"
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transport"
	"github.com/bumaruf/discord-go-vpn/internal/wg"
)

type fakeTransport struct{ rx atomic.Uint64 }

func (f *fakeTransport) Start(*wg.Config) error      { return nil }
func (f *fakeTransport) Ready() error                { return nil }
func (f *fakeTransport) Open(string) (string, error) { return "", nil }
func (f *fakeTransport) Close()                      {}
func (f *fakeTransport) Traffic() (wg.Traffic, error) {
	return wg.Traffic{RxBytes: f.rx.Add(1000)}, nil
}

// serve runs the service on a socket of its own with fake transports, in a config folder with
// no saved token, until the test ends; opts' zero fields take the test's defaults.
func serve(t *testing.T, opts Options) string {
	t.Helper()
	t.Setenv("SUDO_USER", "")
	t.Setenv("SUDO_UID", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	opts.User, opts.Version, opts.Socket = me.Username, "v1.0.0", filepath.Join(t.TempDir(), "control.sock")
	if opts.NewTransport == nil {
		opts.NewTransport = func(routing.Mode, transport.Reporter) (transport.Transport, error) { return &fakeTransport{}, nil }
	}
	if opts.RestartDiscord == nil {
		opts.RestartDiscord = func(string) (string, error) { return "", nil }
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan struct{})
	go func() {
		defer close(served)
		_, _ = Run(ctx, opts)
	}()
	t.Cleanup(func() { cancel(); <-served })
	return opts.Socket
}

func TestServiceRunsTheTunnelForItsClients(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "wg0.conf")
	if err := os.WriteFile(conf, []byte("[Interface]\nPrivateKey = yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=\nAddress = 10.9.0.12/32\n"+
		"[Peer]\nPublicKey = xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=\nEndpoint = 203.0.113.10:51820\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	var discordOutside atomic.Bool
	socket := serve(t, Options{
		ConfigPath:     conf,
		RestartDiscord: func(string) (string, error) { discordOutside.Store(true); return "", nil },
	})

	first := dialWhenUp(t, socket)
	if sess := connect(t, first, control.Request{Op: control.OpConnect}); sess.Profile != "arquivo próprio (wg0.conf)" {
		t.Errorf("session = %+v", sess)
	}
	healthy := nextEvent(t, first, "a healthy tunnel with Discord in it", func(e control.Event) bool {
		return e.Status != nil && e.Status.State == supervisor.StateHealthy && e.Status.DiscordTunneled
	})
	if healthy.Status.Endpoint != "203.0.113.10:51820" {
		t.Errorf("endpoint = %q", healthy.Status.Endpoint)
	}
	if os.Getenv("SUDO_USER") != me.Username {
		t.Error("Discord must open as the service's user")
	}

	// A client arriving later catches up without starting a second tunnel.
	late := dialWhenUp(t, socket)
	nextEvent(t, late, "the running phase", func(e control.Event) bool {
		return e.Hello != nil && e.Hello.Phase == control.PhaseRunning
	})
	nextEvent(t, late, "a reading", func(e control.Event) bool { return e.Reading != nil && e.Reading.Metered })

	if err := first.Send(control.Request{Op: control.OpDisconnect}); err != nil {
		t.Fatal(err)
	}
	nextEvent(t, first, "the idle phase", func(e control.Event) bool {
		return e.Hello != nil && e.Hello.Phase == control.PhaseIdle
	})
	if !discordOutside.Load() {
		t.Error("disconnecting must give Discord back to the normal network")
	}
}

func TestServiceStopsWithItsContextAndTakesItsSocket(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(t.TempDir(), "control.sock")
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan struct{})
	go func() {
		defer close(served)
		_, _ = Run(ctx, Options{User: me.Username, Version: "v1.0.0", Socket: socket})
	}()
	dialWhenUp(t, socket)

	cancel()
	select {
	case <-served:
	case <-time.After(5 * time.Second):
		t.Fatal("Run didn't return after its context ended")
	}
	if _, err := os.Stat(socket); !os.IsNotExist(err) {
		t.Error("the socket outlived the service")
	}
}

// Nobody types a token into the service: without an account and a saved token, the start
// ends saying how to get in.
func TestServiceWithoutAnAccountSaysToSignIn(t *testing.T) {
	socket := serve(t, Options{})

	sess := connect(t, dialWhenUp(t, socket), control.Request{Op: control.OpConnect})
	if sess.Error != "entre na sua conta para ligar o túnel do Discord" {
		t.Errorf("session = %+v, want it to say to sign in", sess)
	}
}

// The token a v1 install left keeps leasing until the legacy cutoff.
func TestServiceLeasesWithTheSavedToken(t *testing.T) {
	socket := serve(t, Options{})
	prov := saveToken(t)

	sess := connect(t, dialWhenUp(t, socket), control.Request{Op: control.OpConnect})
	if sess.Error != "" || sess.Profile != profile.LeaseOrigin || len(prov.Calls("/lease")) != 1 {
		t.Errorf("session = %+v after %d leases, want the saved token's lease", sess, len(prov.Calls("/lease")))
	}
}

func TestServiceForgetsARevokedSavedToken(t *testing.T) {
	socket := serve(t, Options{})
	saveToken(t).LeaseStatus = http.StatusUnauthorized

	sess := connect(t, dialWhenUp(t, socket), control.Request{Op: control.OpConnect})
	if sess.Error != "entre na sua conta para ligar o túnel do Discord" {
		t.Errorf("session = %+v, want it to say to sign in", sess)
	}
	if connectiontoken.Saved() != "" {
		t.Error("the refused token is still saved")
	}
}

func TestAnExpiredSessionFallsBackToTheSavedToken(t *testing.T) {
	socket := serve(t, Options{})
	prov := saveToken(t)

	sess := connect(t, dialWhenUp(t, socket), control.Request{Op: control.OpConnect, Account: refusingAccount(t, "sessão expirada; entre de novo")})
	if sess.Error != "" || len(prov.Calls("/lease")) != 1 {
		t.Errorf("session = %+v after %d leases, want the saved token's lease", sess, len(prov.Calls("/lease")))
	}
}

func TestARefusedSessionSaysWhy(t *testing.T) {
	for _, tc := range []struct {
		name    string
		refused bool // a saved token, refused too
	}{
		{"without a saved token", false},
		{"with a refused saved token", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			socket := serve(t, Options{})
			if tc.refused {
				saveToken(t).LeaseStatus = http.StatusUnauthorized
			}

			sess := connect(t, dialWhenUp(t, socket), control.Request{Op: control.OpConnect, Account: refusingAccount(t, "esta conta está suspensa")})
			if sess.Error != "esta conta está suspensa" {
				t.Errorf("session = %+v, want the server's reason", sess)
			}
			if connectiontoken.Saved() != "" {
				t.Error("the refused token is still saved")
			}
		})
	}
}

// refusingAccount is an account whose server refuses every session with reason.
func refusingAccount(t *testing.T, reason string) *control.AccountSession {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, reason, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	return &control.AccountSession{Server: srv.URL, Session: "gvs_test", Label: "pc"}
}

// saveToken saves a connection token for a fake provisiond, as a v1 install left it.
func saveToken(t *testing.T) *profiletest.Provisiond {
	t.Helper()
	p := profiletest.NewProvisiond(t)
	connectiontoken.Save(connectiontoken.Token{Server: p.URL, Fingerprint: p.Fingerprint(), Invite: "vpn_test"})
	return p
}

// connect sends req and returns the session its start ends with.
func connect(t *testing.T, conn *control.Conn, req control.Request) control.Session {
	t.Helper()
	if err := conn.Send(req); err != nil {
		t.Fatal(err)
	}
	return *nextEvent(t, conn, "the start's end", func(e control.Event) bool { return e.Session != nil }).Session
}

// nextEvent returns the first event from conn that match accepts.
func nextEvent(t *testing.T, conn *control.Conn, what string, match func(control.Event) bool) control.Event {
	t.Helper()
	_ = conn.Raw().SetReadDeadline(time.Now().Add(5 * time.Second))
	defer func() { _ = conn.Raw().SetReadDeadline(time.Time{}) }()
	for {
		var ev control.Event
		if err := conn.Receive(&ev); err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatalf("the service never sent %s", what)
			}
			t.Fatalf("waiting for %s: %v", what, err)
		}
		if match(ev) {
			return ev
		}
	}
}

func dialWhenUp(t *testing.T, socket string) *control.Conn {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		c, err := control.DialPath(socket)
		if err == nil {
			t.Cleanup(func() { _ = c.Close() })
			return c
		}
		if time.Now().After(deadline) {
			t.Fatalf("the service never listened: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
