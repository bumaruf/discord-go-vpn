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
// a client, the app, connects over the control socket.
type service struct {
	cmd     *exec.Cmd
	home    string
	out     *syncBuffer
	discord discordStub
	exited  chan struct{}
}

func startService(t *testing.T) *service {
	t.Helper()
	return startServiceFrom(t, filepath.Join(env.bin, "shade"))
}

func startServiceFrom(t *testing.T, bin string) *service {
	t.Helper()
	return startServiceIn(t, bin, t.TempDir())
}

// startServiceIn starts bin with what an earlier service saved in home.
func startServiceIn(t *testing.T, bin, home string) *service {
	t.Helper()
	// systemd creates it as the unit's RuntimeDirectory.
	if err := os.MkdirAll(filepath.Dir(control.SocketPath), 0o755); err != nil {
		t.Fatal(err)
	}

	s := &service{home: home, out: &syncBuffer{}, discord: newDiscordStub(t, home), exited: make(chan struct{})}
	s.cmd = exec.Command(bin, "service", "-user", "root", "-discord", s.discord.path)
	s.cmd.Env = append(withoutSudo(os.Environ()),
		"HOME="+home,
		"XDG_CONFIG_HOME="+configHome(home),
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

// saveToken leaves a connection token where a v1 install saved it for the service.
func (s *service) saveToken(t *testing.T, token string) string {
	t.Helper()
	return saveTokenIn(t, s.home, token)
}

// saveTokenIn leaves a connection token in home's config folder and returns its path.
func saveTokenIn(t *testing.T, home, token string) string {
	t.Helper()
	path := filepath.Join(configHome(home), "shade", "token")
	writeFile(t, path, token+"\n", 0o600)
	return path
}

// lent is the account session the app lends the service with OpConnect.
func lent(session string) *control.AccountSession {
	return &control.AccountSession{Server: "https://" + publicAPI, Session: session, Label: "e2e-pc"}
}

// controlClient is what the app is to the service.
type controlClient struct {
	conn   *control.Conn
	events chan control.Event
}

// dialService connects to the service and takes its hello, as the app does.
func dialService(t *testing.T) *controlClient {
	t.Helper()
	conn, err := control.Dial()
	if err != nil {
		t.Fatal(err)
	}
	c := attach(t, conn)
	c.waitEvent(t, "its hello", func(e control.Event) bool { return e.Hello != nil })
	return c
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
		direct := 0
		if e.Rooms != nil {
			for _, kind := range e.Rooms.Paths {
				if kind.Direct() {
					direct++
				}
			}
		}
		return e.Rooms != nil && direct == n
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

// A machine coming from v1: the person types only the email and the code, because the app uses the
// token the service holds for the key, and the new account carries Discord.
func TestAV1MachineSignsUpWithTheTokenItHas(t *testing.T) {
	inv := createInvite(t)
	s := startService(t)
	saved := s.saveToken(t, inv.Token)

	notice := startApp(t, t.TempDir(), "saved-token")
	notice.waitOutput(t, "saved connection token: true")

	login := logIn(t, publicAPI, "veio-da-v1@e2e.test", "", "-service")
	if strings.Contains(login.out.String(), "access key asked for") {
		t.Errorf("the app asked for a key with a v1 token at hand:\n%s", login.out.String())
	}
	// A v1 run without the service left its token in the person's own folder too.
	savedHere := saveTokenIn(t, login.home, inv.Token)
	on := login.next(t, "discord")
	if code := on.exitCode(t); code != 0 || !strings.Contains(on.out.String(), "discord tunneled") {
		t.Fatalf("turning Discord on exited %d:\n%s", code, on.out.String())
	}
	assertTunneled(t, s.discord.waitRuns(t, 1)[0])
	if peers := serverPeers(t); len(peers) != 1 {
		t.Fatalf("server peers while connected = %q, want the account's lease", peers)
	}
	for _, path := range []string{saved, savedHere} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s outlived the account's tunnel: %v", path, err)
		}
	}

	// Signed out, as after a logout, the app has no notice to show.
	startApp(t, t.TempDir(), "saved-token").waitOutput(t, "saved connection token: false")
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
	app.send(t, control.Request{Op: control.OpConnect, Account: lent(session)})
	ended := app.waitEvent(t, "the start ending with the reason", func(e control.Event) bool {
		return e.Session != nil && e.Session.Error != ""
	})
	if !strings.Contains(ended.Session.Error, "suspensa") {
		t.Errorf("the start failed with %q, want it to say the account is suspended", ended.Session.Error)
	}
	if peers := serverPeers(t); len(peers) != 0 {
		t.Errorf("server peers = %q, want none for a suspended account", peers)
	}
}
