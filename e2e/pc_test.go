//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
)

// A pc is another person's computer: a network namespace behind a veth, routed by the root
// namespace (their internet) to the server's public address and to the other pcs, running its
// own service. Pc n's side of the veth is 10.30.n.2, the root's 10.30.n.1.
const (
	maxPCs   = 2
	roomsAPI = serverPublic + ":8443"
)

func pcNetns(n int) string { return fmt.Sprintf("e2epc%d", n) }
func pcVeth(n int) string  { return fmt.Sprintf("e2ev%d", n) }
func pcAddr(n int) string  { return fmt.Sprintf("10.30.%d.2", n) }

type pc struct {
	n       int
	netns   string
	runtime string // the service's RuntimeDirectory, one per pc
	home    string // the service's
	discord string
	service *exec.Cmd
	out     *syncBuffer
	exited  chan struct{}
}

func startPC(t *testing.T, n int) *pc {
	t.Helper()
	p := &pc{n: n, netns: pcNetns(n), runtime: t.TempDir(), out: &syncBuffer{}}
	veth, inside := pcVeth(n), pcVeth(n)+"p"
	gateway := fmt.Sprintf("10.30.%d.1", n)

	t.Cleanup(func() { removePC(n) })
	for _, argv := range [][]string{
		{"ip", "netns", "add", p.netns},
		{"ip", "link", "add", veth, "type", "veth", "peer", "name", inside},
		{"ip", "link", "set", inside, "netns", p.netns},
		{"ip", "addr", "add", gateway + "/24", "dev", veth},
		{"ip", "link", "set", veth, "up"},
		{"ip", "-n", p.netns, "addr", "add", pcAddr(n) + "/24", "dev", inside},
		{"ip", "-n", p.netns, "link", "set", inside, "up"},
		{"ip", "-n", p.netns, "link", "set", "lo", "up"},
		{"ip", "-n", p.netns, "route", "add", "default", "via", gateway},
	} {
		runCmd(t, argv[0], argv[1:]...)
	}
	// Docker leaves FORWARD's policy at DROP.
	for _, dir := range []string{"-i", "-o"} {
		runCmd(t, "iptables", "-I", "FORWARD", "1", dir, veth, "-j", "ACCEPT")
	}

	p.home = t.TempDir()
	p.discord = newDiscordStub(t, p.home).path
	t.Cleanup(func() {
		p.stopService()
		if t.Failed() {
			t.Logf("pc %d service output:\n%s", n, p.out.String())
		}
	})
	p.startService(t)
	return p
}

func (p *pc) startService(t *testing.T) {
	t.Helper()
	// The pc gets no system bus: its resolvectl would reach the host's resolved and set the DNS
	// of the host's link with shade0's ifindex from the pc's namespace (the runner's eth0).
	cmd := exec.Command("ip", "netns", "exec", p.netns, "sh", "-c",
		`{ [ ! -d /run/dbus ] || mount --bind "$0" /run/dbus; } && exec "$@"`, t.TempDir(),
		filepath.Join(env.bin, "shade"), "service", "-user", "root", "-discord", p.discord)
	cmd.Env = append(withoutSudo(os.Environ()),
		"HOME="+p.home,
		"XDG_CONFIG_HOME="+configHome(p.home),
		"RUNTIME_DIRECTORY="+p.runtime,
		"SSL_CERT_FILE="+env.publicCA,
	)
	cmd.Stdout, cmd.Stderr = p.out, p.out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	p.service, p.exited = cmd, exited
	go func() { _ = cmd.Wait(); close(exited) }()
	if err := waitFor(func() bool {
		conn, err := control.DialPath(p.socket())
		if err == nil {
			_ = conn.Close()
		}
		return err == nil
	}); err != nil {
		t.Fatalf("pc %d's service never opened %s", p.n, p.socket())
	}
}

func (p *pc) stopService() {
	if p.service == nil {
		return
	}
	_ = p.service.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.exited:
	case <-time.After(waitTimeout):
		_ = p.service.Process.Kill()
		<-p.exited
	}
}

// removePC undoes startPC, also after a run that was killed.
func removePC(n int) {
	if pids, err := exec.Command("ip", "netns", "pids", pcNetns(n)).Output(); err == nil {
		for _, pid := range strings.Fields(string(pids)) {
			_ = exec.Command("kill", "-9", pid).Run()
		}
	}
	_ = exec.Command("ip", "netns", "del", pcNetns(n)).Run()
	_ = exec.Command("ip", "link", "del", pcVeth(n)).Run()
	for _, rule := range [][]string{
		{"-i", pcVeth(n), "-j", "ACCEPT"},
		{"-o", pcVeth(n), "-j", "ACCEPT"},
		blockDirectRule(n),
	} {
		// A killed run may have left a rule more than once.
		for exec.Command("iptables", append([]string{"-D", "FORWARD"}, rule...)...).Run() == nil {
			continue
		}
	}
}

// cable puts both pcs on one more network, with nothing between them.
func cable(t *testing.T, a, b *pc) {
	t.Helper()
	const left, right = "e2elan1", "e2elan2"
	runCmd(t, "ip", "link", "add", left, "netns", a.netns, "type", "veth", "peer", "name", right, "netns", b.netns)
	for _, end := range []struct{ netns, link, addr string }{{a.netns, left, "192.168.77.1/24"}, {b.netns, right, "192.168.77.2/24"}} {
		runCmd(t, "ip", "-n", end.netns, "addr", "add", end.addr, "dev", end.link)
		runCmd(t, "ip", "-n", end.netns, "link", "set", end.link, "up")
	}
}

// blockDirect drops the UDP between pc a and the other pcs, as a strict NAT does, so the
// rooms (and transfers) can only meet through the server, until unblock or the test ends.
func blockDirect(t *testing.T, a *pc) (unblock func()) {
	t.Helper()
	runCmd(t, "iptables", append([]string{"-I", "FORWARD", "1"}, blockDirectRule(a.n)...)...)
	unblock = func() {
		_ = exec.Command("iptables", append([]string{"-D", "FORWARD"}, blockDirectRule(a.n)...)...).Run()
	}
	t.Cleanup(unblock)
	return unblock
}

// blockDirectRule leaves alone the UDP to and from the server, which the root namespace
// receives itself and so never forwards.
func blockDirectRule(n int) []string {
	return []string{"-i", pcVeth(n), "-p", "udp", "-d", "10.30.0.0/16", "-j", "DROP"}
}

func (p *pc) socket() string { return filepath.Join(p.runtime, "control.sock") }

// dial connects to the pc's service as its app does.
func (p *pc) dial(t *testing.T) *controlClient {
	t.Helper()
	conn, err := control.DialPath(p.socket())
	if err != nil {
		t.Fatal(err)
	}
	c := attach(t, conn)
	c.waitEvent(t, "its hello", func(e control.Event) bool { return e.Hello != nil })
	return c
}

// roomsUp lends the pc's service the account session, as the app does.
func (p *pc) roomsUp(t *testing.T, session string) *controlClient {
	t.Helper()
	app := p.dial(t)
	app.send(t, control.Request{Op: control.OpRoomsUp, Rooms: &control.AccountSession{
		Server: "https://" + roomsAPI, Session: session, Label: "e2e-pc" + strconv.Itoa(p.n),
	}})
	return app
}

// start runs a command inside the pc.
func (p *pc) start(t *testing.T, name string, args ...string) (*exec.Cmd, *syncBuffer) {
	t.Helper()
	cmd := exec.Command("ip", append([]string{"netns", "exec", p.netns, name}, args...)...)
	return cmd, startCmd(t, cmd)
}

// startCmd runs cmd until the test ends and returns its output.
func startCmd(t *testing.T, cmd *exec.Cmd) *syncBuffer {
	t.Helper()
	out := &syncBuffer{}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	return out
}

// ip is what the ip command prints in the pc.
func (p *pc) ip(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("ip", append([]string{"-n", p.netns}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("ip %s in pc %d: %v\n%s", strings.Join(args, " "), p.n, err, out)
	}
	return string(out)
}

// reach checks that from reaches to's addr over TCP.
func reach(t *testing.T, from, to *pc, addr string) {
	t.Helper()
	to.listen(t, addr+":7000")
	if out, ok := from.dials(addr); !ok {
		t.Fatalf("pc %d did not reach %s: %s", from.n, addr, out)
	}
}

// waitReach is reach while the peers of both pcs may still be moving between the relay and a
// direct path.
func waitReach(t *testing.T, from, to *pc, addr string) {
	t.Helper()
	to.listen(t, addr+":7000")
	var out string
	if err := waitFor(func() (ok bool) { out, ok = from.dials(addr); return ok }); err != nil {
		t.Fatalf("pc %d never reached %s: %s", from.n, addr, out)
	}
}

// noReach checks that from doesn't reach to's addr, with to listening on every address so that
// only the network can be what fails.
func noReach(t *testing.T, from, to *pc, addr string) {
	t.Helper()
	stop := to.listen(t, "0.0.0.0:7000")
	defer stop()
	if out, ok := from.dials(addr); ok {
		t.Fatalf("pc %d reached %s: %s", from.n, addr, out)
	}
}

// listen answers one connection to target in the pc, until stop.
func (p *pc) listen(t *testing.T, target string) (stop func()) {
	t.Helper()
	cmd, out := p.start(t, filepath.Join(env.bin, "probe"), "listen", target)
	if err := waitFor(func() bool { return strings.Contains(out.String(), "listening") }); err != nil {
		t.Fatalf("probe never listened on %s in pc %d: %s", target, p.n, out.String())
	}
	return func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }
}

// dials says whether a probe listening at addr answers the pc.
func (p *pc) dials(addr string) (out string, ok bool) {
	raw, err := exec.Command("ip", "netns", "exec", p.netns, filepath.Join(env.bin, "probe"), "dial", addr+":7000").CombinedOutput()
	out = strings.TrimSpace(string(raw))
	return out, err == nil && out == "pong"
}

// app runs an appdriver command in the pc as account's person, talking to the pc's service:
// the socket's fixed path is bound to the pc's own in the mount namespace ip netns exec makes.
func (p *pc) app(t *testing.T, account *client, args ...string) *client {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(control.SocketPath), 0o755); err != nil {
		t.Fatal(err)
	}
	via := []string{"ip", "netns", "exec", p.netns, "sh", "-c",
		`mount --bind "$0" ` + filepath.Dir(control.SocketPath) + ` && exec "$@"`, p.runtime}
	return startAppVia(t, account.home, via, args...)
}

// click is app for a command that ends by itself, which it waits for.
func (p *pc) click(t *testing.T, account *client, args ...string) *client {
	t.Helper()
	c := p.app(t, account, args...)
	if code := c.exitCode(t); code != 0 {
		t.Fatalf("%q exited %d:\n%s", args, code, c.out.String())
	}
	return c
}

// slowDown caps what reaches the pc, so a transfer lasts long enough to cut it midway.
func (p *pc) slowDown(t *testing.T, rate string) {
	t.Helper()
	runCmd(t, "tc", "qdisc", "add", "dev", pcVeth(p.n), "root", "tbf", "rate", rate, "burst", "64kb", "latency", "1s")
}

// relayBytes is everything wg1 carried so far, both ways, for every peer.
func relayBytes(t *testing.T) int64 {
	t.Helper()
	out, err := exec.Command("wg", "show", serverRoomsIface, "transfer").Output()
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		for _, f := range fields[1:] {
			n, err := strconv.ParseInt(f, 10, 64)
			if err != nil {
				t.Fatalf("wg show transfer: %q", line)
			}
			total += n
		}
	}
	return total
}
