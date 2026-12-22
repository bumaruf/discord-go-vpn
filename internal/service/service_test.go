//go:build linux && !android

package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/user"
	"path/filepath"
	"strings"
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
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	var discordOutside atomic.Bool
	socket := serve(t, Options{
		RestartDiscord: func(string) (string, error) { discordOutside.Store(true); return "", nil },
	})

	first := dialWhenUp(t, socket)
	if sess := connect(t, first, control.Request{Op: control.OpConnect, Account: leasingAccount(t)}); sess.Profile != profile.LeaseOrigin {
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

// The app takes a status as a tunnel up, and an error as about the account signed in now.
func TestAnEndedTunnelIsNotReplayed(t *testing.T) {
	for name, account := range map[string]*control.AccountSession{
		"after a disconnect":    leasingAccount(t),
		"after a refused start": refusingAccount(t, "sua sessão expirou"),
	} {
		t.Run(name, func(t *testing.T) {
			socket := serve(t, Options{})
			first := dialWhenUp(t, socket)
			if sess := connect(t, first, control.Request{Op: control.OpConnect, Account: account}); sess.Error == "" {
				nextEvent(t, first, "a status", func(e control.Event) bool { return e.Status != nil })
				if err := first.Send(control.Request{Op: control.OpDisconnect}); err != nil {
					t.Fatal(err)
				}
			}
			idle := func(e control.Event) bool { return e.Hello != nil && e.Hello.Phase == control.PhaseIdle }
			nextEvent(t, first, "the idle phase", idle)

			late := dialWhenUp(t, socket)
			nextEvent(t, late, "the idle phase", idle)
			if err := late.Send(control.Request{Op: control.OpConnect, Account: account}); err != nil {
				t.Fatal(err)
			}
			next := nextEvent(t, late, "the next start", func(control.Event) bool { return true })
			if next.Hello == nil || next.Hello.Phase != control.PhaseStarting {
				t.Errorf("a client that came after the end was told %+v", next)
			}
		})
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

// The v2 leases only with an account: a connection token a v1 install left here carries nothing.
func TestServiceWithoutAnAccountSaysToSignIn(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved bool
	}{
		{"without a saved token", false},
		{"with a saved token", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			socket := serve(t, Options{})
			var prov *profiletest.Provisiond
			if tc.saved {
				prov = saveToken(t)
			}

			sess := connect(t, dialWhenUp(t, socket), control.Request{Op: control.OpConnect})
			if sess.Error != "entre na sua conta para ligar o túnel do Discord" {
				t.Errorf("session = %+v, want it to say to sign in", sess)
			}
			if prov != nil && len(prov.Calls("/lease")) != 0 {
				t.Error("the service leased with the saved token")
			}
		})
	}
}

func TestARefusedSessionSaysWhy(t *testing.T) {
	socket := serve(t, Options{})
	prov := saveToken(t)

	sess := connect(t, dialWhenUp(t, socket), control.Request{Op: control.OpConnect, Account: refusingAccount(t, "esta conta está suspensa")})
	if sess.Error != "esta conta está suspensa" {
		t.Errorf("session = %+v, want the server's reason", sess)
	}
	if len(prov.Calls("/lease")) != 0 {
		t.Error("the service fell back to the saved token")
	}
	if connectiontoken.Saved() == "" {
		t.Error("a refused session dropped the saved token")
	}
}

func TestAnAccountTunnelForgetsTheSavedToken(t *testing.T) {
	socket := serve(t, Options{})
	saveToken(t)

	first := dialWhenUp(t, socket)
	connect(t, first, control.Request{Op: control.OpConnect, Account: leasingAccount(t)})
	nextEvent(t, first, "a healthy tunnel", func(e control.Event) bool {
		return e.Status != nil && e.Status.State == supervisor.StateHealthy
	})
	if connectiontoken.Saved() != "" {
		t.Error("the saved token outlived the account's tunnel")
	}
	hello := nextEvent(t, dialWhenUp(t, socket), "its hello", func(e control.Event) bool { return e.Hello != nil })
	if hello.Hello.SavedConnectionToken {
		t.Errorf("hello = %+v, want no saved token", hello.Hello)
	}
}

func TestAnAccountWhoseServerDoesNotAnswerKeepsTheSavedToken(t *testing.T) {
	socket := serve(t, Options{})
	saveToken(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	conn := dialWhenUp(t, socket)
	connect(t, conn, control.Request{Op: control.OpConnect, Account: &control.AccountSession{Server: srv.URL, Session: "gvs_test", Label: "pc"}})
	nextEvent(t, conn, "a failed attempt", func(e control.Event) bool { return e.Status != nil && e.Status.LastError != "" })
	if connectiontoken.Saved() == "" {
		t.Error("a server that didn't answer dropped the saved token")
	}
}

// The window signs up someone coming from v1 with the token a v1 install saved for the service,
// which only the service can read.
func TestServiceGreetsWithWhetherAConnectionTokenIsSaved(t *testing.T) {
	for _, saved := range []bool{false, true} {
		t.Run(fmt.Sprint(saved), func(t *testing.T) {
			socket := serve(t, Options{})
			if saved {
				saveToken(t)
			}

			hello := nextEvent(t, dialWhenUp(t, socket), "its hello", func(e control.Event) bool { return e.Hello != nil })
			if hello.Hello.SavedConnectionToken != saved {
				t.Errorf("hello = %+v, want saved_connection_token %v", hello.Hello, saved)
			}
			if saved && connectiontoken.Saved() == "" {
				t.Error("the service dropped the saved token")
			}
		})
	}
}

func TestServiceTradesItsV1TokenForAPass(t *testing.T) {
	socket := serve(t, Options{})
	conn := dialWhenUp(t, socket)
	ask := func() control.InvitePass {
		t.Helper()
		if err := conn.Send(control.Request{Op: control.OpInvitePass, Email: "bia@x.dev"}); err != nil {
			t.Fatal(err)
		}
		return *nextEvent(t, conn, "the pass", func(e control.Event) bool { return e.InvitePass != nil }).InvitePass
	}
	if got := ask(); got.Error == "" || got.Key != "" {
		t.Errorf("without a token = %+v, want why not", got)
	}
	prov := saveToken(t)
	if got := ask(); got != (control.InvitePass{Email: "bia@x.dev", Key: profiletest.PassKey("bia@x.dev")}) {
		t.Errorf("with a token = %+v", got)
	}
	prov.PassStatus = http.StatusUnauthorized
	if got := ask(); !strings.Contains(got.Error, "revogado") || connectiontoken.Saved() == "" {
		t.Errorf("a revoked token = %+v", got)
	}
}

// leasingAccount is an account whose server leases Discord's tunnel, as /v2 does.
func leasingAccount(t *testing.T) *control.AccountSession {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/lease" {
			_, _ = w.Write([]byte(`{"id":"l1","address":"10.9.0.12/32","dns":"10.9.0.1",` +
				`"server_pubkey":"xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=","endpoint":"203.0.113.10:51820","ttl_seconds":180}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return &control.AccountSession{Server: srv.URL, Session: "gvs_test", Label: "pc"}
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
