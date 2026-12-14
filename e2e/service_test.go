//go:build e2e

package e2e

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

// service is the Linux service as install.sh's unit runs it: root, owning the tunnel, idle until
// a client (the tray, the app, the screen) connects over the control socket.
type service struct {
	cmd     *exec.Cmd
	out     *syncBuffer
	discord discordStub
	exited  chan struct{}
}

func startService(t *testing.T) *service {
	t.Helper()
	// systemd creates it as the unit's RuntimeDirectory.
	if err := os.MkdirAll(filepath.Dir(control.SocketPath), 0o755); err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	s := &service{out: &syncBuffer{}, discord: newDiscordStub(t, home), exited: make(chan struct{})}
	s.cmd = exec.Command(filepath.Join(env.bin, "shade"), "service", "-user", "root", "-discord", s.discord.path)
	s.cmd.Env = append(withoutSudo(os.Environ()),
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, "config"),
		"SSL_CERT_FILE="+env.publicCA,
	)
	s.cmd.Stdout, s.cmd.Stderr = s.out, s.out
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.cmd.Wait(); close(s.exited) }()
	t.Cleanup(func() {
		_ = s.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-s.exited:
		case <-time.After(waitTimeout):
			_ = s.cmd.Process.Kill()
			<-s.exited
		}
		_ = exec.Command("pkill", "-9", "-x", "Discord").Run()
		if t.Failed() {
			t.Logf("service output:\n%s", s.out.String())
		}
	})
	if err := waitFor(func() bool { _, err := os.Stat(control.SocketPath); return err == nil }); err != nil {
		t.Fatalf("the service never opened %s", control.SocketPath)
	}
	return s
}

// controlClient is what the tray and the app are to the service.
type controlClient struct {
	conn   *control.Conn
	events chan control.Event
}

func dialService(t *testing.T) *controlClient {
	t.Helper()
	conn, err := control.Dial()
	if err != nil {
		t.Fatal(err)
	}
	return attach(t, conn)
}

// attach reads conn's events as a client of the service does.
func attach(t *testing.T, conn *control.Conn) *controlClient {
	t.Helper()
	c := &controlClient{conn: conn, events: make(chan control.Event, 256)}
	go func() {
		defer close(c.events)
		for {
			var e control.Event
			if conn.Receive(&e) != nil {
				return
			}
			c.events <- e
		}
	}()
	t.Cleanup(func() { _ = conn.Close() })
	return c
}

func (c *controlClient) send(t *testing.T, r control.Request) {
	t.Helper()
	if err := c.conn.Send(r); err != nil {
		t.Fatal(err)
	}
}

// waitEvent returns the first event match accepts, failing on a session error it doesn't.
func (c *controlClient) waitEvent(t *testing.T, what string, match func(control.Event) bool) control.Event {
	t.Helper()
	deadline := time.After(waitTimeout)
	for {
		select {
		case e, ok := <-c.events:
			if !ok {
				t.Fatalf("the service closed the connection while waiting for %s", what)
			}
			if match(e) {
				return e
			}
			if e.Session != nil && e.Session.Error != "" {
				t.Fatalf("the service failed while waiting for %s: %s", what, e.Session.Error)
			}
		case <-deadline:
			t.Fatalf("the service never sent %s", what)
		}
	}
}

// waitDirect returns the first rooms status that reaches n members directly.
func (c *controlClient) waitDirect(t *testing.T, n int) control.RoomsStatus {
	t.Helper()
	e := c.waitEvent(t, "members reached directly", func(e control.Event) bool {
		return e.Rooms != nil && len(e.Rooms.Direct) == n
	})
	return *e.Rooms
}

// waitConnected returns the first rooms status with the room network up in rooms rooms.
func (c *controlClient) waitConnected(t *testing.T, rooms int) control.RoomsStatus {
	t.Helper()
	e := c.waitEvent(t, "the room network up", func(e control.Event) bool {
		return e.Rooms != nil && e.Rooms.State == roomsupervisor.StateConnected && len(e.Rooms.Addresses) == rooms
	})
	return *e.Rooms
}

func connected(e control.Event) bool {
	return e.Status != nil && e.Status.State == supervisor.StateHealthy && e.Status.DiscordTunneled
}

func TestServiceAsksForTheTokenAndCarriesDiscord(t *testing.T) {
	inv := createInvite(t)
	s := startService(t)
	tray := dialService(t)
	tray.waitEvent(t, "its hello", func(e control.Event) bool { return e.Hello != nil })

	tray.send(t, control.Request{Op: control.OpConnect})
	tray.waitEvent(t, "the token question", func(e control.Event) bool { return e.Ask })
	tray.send(t, control.Request{Op: control.OpToken, Token: inv.Token})
	tray.waitEvent(t, "a healthy tunnel with Discord in it", connected)

	inside := s.discord.waitRuns(t, 1)[0]
	assertTunneled(t, inside)
	if peers := serverPeers(t); len(peers) != 1 {
		t.Fatalf("server peers while connected = %q, want the service's lease", peers)
	}

	tray.send(t, control.Request{Op: control.OpDisconnect})

	if err := waitFor(func() bool { return len(serverPeers(t)) == 0 && !netnsExists(clientNetns) }); err != nil {
		t.Fatalf("after disconnect: server peers %q, namespace left: %v", serverPeers(t), netnsExists(clientNetns))
	}
	if err := waitFor(func() bool { return !inside.alive() }); err != nil {
		t.Fatal("the Discord inside the tunnel is still running after disconnect")
	}
	assertOutside(t, s.discord.waitRuns(t, 2)[1])
}

func TestServiceLeasesWithTheAccount(t *testing.T) {
	session := signUp(t, "conta@e2e.test").sessionToken(t)
	s := startService(t)
	app := dialService(t)
	app.waitEvent(t, "its hello", func(e control.Event) bool { return e.Hello != nil })

	// What the desktop app sends: the account it holds, lent to the service.
	app.send(t, control.Request{Op: control.OpConnect, Account: &control.AccountSession{
		Server: "https://" + publicAPI, Session: session, Label: "e2e-pc",
	}})
	app.waitEvent(t, "a healthy tunnel with Discord in it", func(e control.Event) bool {
		if e.Ask {
			t.Fatal("the service asked for a token although an account was lent")
		}
		return connected(e)
	})
	assertTunneled(t, s.discord.waitRuns(t, 1)[0])
	if peers := serverPeers(t); len(peers) != 1 {
		t.Fatalf("server peers while connected = %q, want the account's lease", peers)
	}
}

func TestServiceSaysASuspendedAccountIsSuspended(t *testing.T) {
	const email = "suspensa@e2e.test"
	session := signUp(t, email).sessionToken(t)
	var list struct {
		Accounts []struct{ ID, Email string }
	}
	admin(t, http.MethodGet, "/admin/accounts", nil, &list)
	i := slices.IndexFunc(list.Accounts, func(a struct{ ID, Email string }) bool { return a.Email == email })
	if i < 0 {
		t.Fatalf("no account for %s: %+v", email, list.Accounts)
	}
	admin(t, http.MethodPost, "/admin/accounts/"+list.Accounts[i].ID+"/suspend", nil, nil)

	startService(t)
	app := dialService(t)
	app.waitEvent(t, "its hello", func(e control.Event) bool { return e.Hello != nil })
	app.send(t, control.Request{Op: control.OpConnect, Account: &control.AccountSession{
		Server: "https://" + publicAPI, Session: session, Label: "e2e-pc",
	}})
	ended := app.waitEvent(t, "the start ending with the reason", func(e control.Event) bool {
		if e.Ask {
			t.Fatal("the service asked for a token for a refused account")
		}
		return e.Session != nil && e.Session.Error != ""
	})
	if !strings.Contains(ended.Session.Error, "suspensa") {
		t.Errorf("the start failed with %q, want it to say the account is suspended", ended.Session.Error)
	}
	if peers := serverPeers(t); len(peers) != 0 {
		t.Errorf("server peers = %q, want none for a suspended account", peers)
	}
}
