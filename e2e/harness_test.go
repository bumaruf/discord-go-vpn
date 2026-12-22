//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
)

// The server side lives in the root namespace: its WireGuard interface holds the subnet's .1,
// where a stand-in for Discord's servers answers. The client's namespace routes everything
// through the tunnel, so that address answers there only through it.
const (
	serverIface   = "wge2e0"
	serverAddr    = "10.9.0.1"
	tunnelPort    = "51820"
	provisiondAPI = "127.0.0.1:51821"
	gatewayPort   = "8080"
	publicAPI     = "127.0.0.1:8443" // Caddy's place: /v2 with a certificate the client trusts
	appURL        = "https://app.e2e.test"
	panelSecret   = "e2e-panel-secret"
	clientNetns   = "discord-vpn"

	// wg1's stand-in, and the server's public address as the pcs of pc_test.go see it, where
	// /v2 and wg1 answer.
	serverRoomsIface = "wge2e1"
	roomsPort        = "51822"
	serverRoomsAddr  = "10.20.0.1/16"
	serverPublic     = "10.30.0.1"
	roomsFirewall    = "../server/rooms-firewall.sh"

	waitTimeout = 30 * time.Second
)

var serverSubnet = netip.MustParsePrefix(serverAddr + "/24")

var env struct {
	bin         string // the built binaries
	work        string
	mongoURI    string
	database    string
	server      *exec.Cmd
	serverLog   *syncBuffer
	fingerprint string
	resend      *fakeResend
	publicCA    string // the CA file behind publicAPI's certificate, for SSL_CERT_FILE
}

// harnessDeadline fails a run that hangs outside the tests, where go test's -timeout doesn't
// reach, with every goroutine's stack, before CI cancels the job and its log with it.
const harnessDeadline = 15 * time.Minute

func TestMain(m *testing.M) {
	debug.SetTraceback("all")
	watchdog := time.AfterFunc(harnessDeadline, func() { panic("e2e: the harness hung") })
	defer watchdog.Stop()
	code, err := run(m)
	if err != nil {
		log.Print(err)
		code = 1
	}
	os.Exit(code)
}

// run fails instead of skipping when the machine can't host the test: make e2e is asked for
// on purpose, and a skip would read as a pass.
func run(m *testing.M) (int, error) {
	if os.Geteuid() != 0 {
		return 1, fmt.Errorf("e2e needs root: it creates network namespaces and WireGuard interfaces")
	}
	for _, tool := range []string{"ip", "iptables", "wg", "curl", "pkill", "sudo"} {
		if _, err := exec.LookPath(tool); err != nil {
			return 1, fmt.Errorf("e2e needs %s on PATH", tool)
		}
	}
	env.mongoURI = os.Getenv("E2E_MONGODB_URI")
	if env.mongoURI == "" {
		env.mongoURI = "mongodb://127.0.0.1:27017"
	}
	env.database = fmt.Sprintf("e2e_%d", time.Now().UnixNano())

	work, err := os.MkdirTemp("", "shade-e2e-")
	if err != nil {
		return 1, err
	}
	env.work = work
	env.bin = filepath.Join(work, "bin")
	defer os.RemoveAll(work)

	if err := build(); err != nil {
		return 1, err
	}
	removeLeftovers()
	resolverBefore := hostResolver()
	log.Print("e2e: starting the server side")
	stopServer, err := startServer()
	defer func() {
		log.Print("e2e: stopping the server side")
		stopServer()
	}()
	if err != nil {
		return 1, err
	}
	code := m.Run()
	if code != 0 {
		log.Printf("provisiond log:\n%s", env.serverLog.String())
	}
	if err := restoreHostResolver(resolverBefore); err != nil {
		return 1, err
	}
	return code, nil
}

// hostResolver is systemd-resolved's DNS servers and domains per link ("dns eth0" →
// "168.63.129.16"), or nil without resolved, as in a container.
func hostResolver() map[string]string {
	state := map[string]string{}
	for _, kind := range []string{"dns", "domain"} {
		out, err := exec.Command("resolvectl", kind).Output()
		if err != nil {
			return nil
		}
		for _, line := range strings.Split(string(out), "\n") {
			if m := resolverLink.FindStringSubmatch(line); m != nil {
				state[kind+" "+m[1]] = strings.TrimSpace(m[2])
			}
		}
	}
	return state
}

var resolverLink = regexp.MustCompile(`^Link \d+ \((\S+)\):(.*)$`)

// restoreHostResolver puts back every link setting a test changed and fails the run: a CI
// runner left with another DNS can't reach GitHub to end the job, which then times out
// without a log.
func restoreHostResolver(before map[string]string) error {
	if before == nil {
		return nil
	}
	after := hostResolver()
	var changed []string
	for key, was := range before {
		if after[key] == was {
			continue
		}
		changed = append(changed, fmt.Sprintf("%s: %q, was %q", key, after[key], was))
		kind, link, _ := strings.Cut(key, " ")
		args := append([]string{kind, link}, strings.Fields(was)...)
		if len(args) == 2 {
			args = append(args, "")
		}
		_ = exec.Command("resolvectl", args...).Run()
	}
	if changed != nil {
		return fmt.Errorf("e2e: a test changed the host's resolver (restored): %s", strings.Join(changed, "; "))
	}
	return nil
}

func build() error {
	for name, pkg := range map[string]string{
		"shade":        "./cmd/shade",
		"provisiond":   "./cmd/provisiond",
		"wireguard-go": "golang.zx2c4.com/wireguard",
		"probe":        "./e2e/probe",
		"appdriver":    "./e2e/appdriver",
	} {
		// Without VCS stamping: under sudo, git would refuse a checkout another user owns.
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", filepath.Join(env.bin, name), pkg)
		cmd.Dir = ".."
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("building %s: %v\n%s", name, err, out)
		}
	}
	return nil
}

// startServer brings up what server/ brings up on the VPS: the tunnel interface, provisiond and
// the database; plus the stand-in gateway. The returned func undoes it all, even half done.
func startServer() (func(), error) {
	var undo []func()
	stop := func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}

	closeIface, err := startInterface(serverIface, tunnelPort, serverAddr+"/"+strconv.Itoa(serverSubnet.Bits()))
	undo = append(undo, closeIface)
	if err != nil {
		return stop, err
	}
	closeRooms, err := startRooms()
	undo = append(undo, closeRooms)
	if err != nil {
		return stop, err
	}

	// The gateway answers with the address the request came from, so a Discord can tell the
	// tunnel (its lease's address) from the host (the gateway's own).
	gateway := &http.Server{Addr: net.JoinHostPort(serverAddr, gatewayPort), Handler: http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			host, _, _ := net.SplitHostPort(r.RemoteAddr)
			_, _ = io.WriteString(w, host)
		})}
	listener, err := net.Listen("tcp", gateway.Addr)
	if err != nil {
		return stop, fmt.Errorf("gateway: %w", err)
	}
	go func() { _ = gateway.Serve(listener) }()
	undo = append(undo, func() { _ = gateway.Close() })

	env.resend = startFakeResend()
	undo = append(undo, env.resend.close)

	state := filepath.Join(env.work, "server")
	env.serverLog = &syncBuffer{}
	env.server = exec.Command(filepath.Join(env.bin, "provisiond"),
		"-listen", provisiondAPI,
		"-interface", serverIface,
		"-endpoint", "127.0.0.1:"+tunnelPort,
		"-cert", filepath.Join(state, "provisiond.crt"),
		"-key", filepath.Join(state, "provisiond.key"),
		"-leases", filepath.Join(state, "leases.json"),
		"-rooms-interface", serverRoomsIface,
		"-rooms-endpoint", net.JoinHostPort(serverPublic, roomsPort),
		"-rooms-connections", filepath.Join(state, "rooms.json"),
	)
	env.server.Env = append(os.Environ(),
		"MONGODB_URI="+env.mongoURI,
		"MONGODB_DB="+env.database,
		"VPN_PANEL_SECRET="+panelSecret,
		"RESEND_API_KEY=re_e2e",
		"RESEND_API_URL="+env.resend.url,
		"MAIL_FROM=Shade <login@e2e.test>",
		"APP_URL="+appURL,
	)
	env.server.Stdout, env.server.Stderr = env.serverLog, env.serverLog
	if err := os.MkdirAll(state, 0o700); err != nil {
		return stop, err
	}
	if err := env.server.Start(); err != nil {
		return stop, fmt.Errorf("starting provisiond: %w", err)
	}
	undo = append(undo, func() {
		_ = env.server.Process.Signal(syscall.SIGTERM)
		_ = env.server.Wait()
		dropDatabase()
	})

	fingerprint := regexp.MustCompile(`PROVISIOND_FINGERPRINT\):\s+(\S+)`)
	if err := waitFor(func() bool { return fingerprint.MatchString(env.serverLog.String()) }); err != nil {
		return stop, fmt.Errorf("provisiond never came up:\n%s", env.serverLog.String())
	}
	env.fingerprint = fingerprint.FindStringSubmatch(env.serverLog.String())[1]

	closeFront, err := startPublicFront()
	undo = append(undo, closeFront)
	return stop, err
}

// startInterface brings up one of the server's WireGuard interfaces with a fresh key, in the
// kernel as the VPS does, or with wireguard-go where the kernel has no WireGuard.
func startInterface(name, port, addr string) (func(), error) {
	stop := func() { _ = exec.Command("ip", "link", "del", name).Run() }
	if exec.Command("ip", "link", "add", name, "type", "wireguard").Run() != nil {
		out := &syncBuffer{}
		wgGo := exec.Command(filepath.Join(env.bin, "wireguard-go"), "-f", name)
		wgGo.Env = append(os.Environ(), "WG_I_PREFER_BUGGY_USERSPACE_TO_POLISHED_KMOD=1")
		wgGo.Stdout, wgGo.Stderr = out, out
		if err := wgGo.Start(); err != nil {
			return func() {}, fmt.Errorf("starting wireguard-go: %w", err)
		}
		removeIface := stop
		stop = func() {
			_ = wgGo.Process.Kill()
			_ = wgGo.Wait()
			removeIface()
		}
		if err := waitFor(func() bool { return exec.Command("wg", "show", name).Run() == nil }); err != nil {
			return stop, fmt.Errorf("%s never came up; wireguard-go said:\n%s", name, out.String())
		}
	}

	key, err := exec.Command("wg", "genkey").Output()
	if err != nil {
		return stop, fmt.Errorf("wg genkey: %w", err)
	}
	// Through stdin: on the CI runner, wg as root gets EACCES opening a key file in /tmp.
	setKey := exec.Command("wg", "set", name, "private-key", "/dev/stdin", "listen-port", port)
	setKey.Stdin = bytes.NewReader(key)
	if out, err := setKey.CombinedOutput(); err != nil {
		return stop, fmt.Errorf("wg set %s: %v\n%s", name, err, out)
	}
	for _, argv := range [][]string{
		{"ip", "addr", "add", addr, "dev", name},
		{"ip", "link", "set", name, "up"},
	} {
		if err := runArgv(argv); err != nil {
			return stop, err
		}
	}
	return stop, nil
}

// startRooms brings up wg1 as server/wg-up.sh does, with its firewall, plus the server's
// public address the pcs reach it on, and forwarding between them.
func startRooms() (func(), error) {
	var undo []func()
	stop := func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}
	closeIface, err := startInterface(serverRoomsIface, roomsPort, serverRoomsAddr)
	undo = append(undo, closeIface)
	if err != nil {
		return stop, err
	}

	undo = append(undo, func() { _ = exec.Command("sh", roomsFirewall, "down", serverRoomsIface).Run() })
	if err := runArgv([]string{"sh", roomsFirewall, "up", serverRoomsIface}); err != nil {
		return stop, err
	}
	undo = append(undo, func() { _ = exec.Command("ip", "addr", "del", serverPublic+"/32", "dev", "lo").Run() })
	if err := runArgv([]string{"ip", "addr", "add", serverPublic + "/32", "dev", "lo"}); err != nil {
		return stop, err
	}
	forwarding, err := os.ReadFile(ipForward)
	if err != nil {
		return stop, err
	}
	undo = append(undo, func() { _ = os.WriteFile(ipForward, forwarding, 0o644) })
	return stop, os.WriteFile(ipForward, []byte("1\n"), 0o644)
}

const ipForward = "/proc/sys/net/ipv4/ip_forward"

func runArgv(argv []string) error {
	if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %v\n%s", strings.Join(argv, " "), err, out)
	}
	return nil
}

// removeLeftovers clears what a run killed before its cleanup left behind.
func removeLeftovers() {
	_ = exec.Command("ip", "link", "del", serverIface).Run()
	_ = exec.Command("ip", "link", "del", serverRoomsIface).Run()
	_ = exec.Command("sh", roomsFirewall, "down", serverRoomsIface).Run()
	_ = exec.Command("ip", "addr", "del", serverPublic+"/32", "dev", "lo").Run()
	for n := 1; n <= maxPCs; n++ {
		removePC(n)
	}
	_ = exec.Command("ip", "netns", "del", clientNetns).Run()
	_ = exec.Command("pkill", "-9", "-x", "Discord").Run()
}

func dropDatabase() {
	_ = onDatabase(func(ctx context.Context, db *mongo.Database) error { return db.Drop(ctx) })
}

func onDatabase(f func(context.Context, *mongo.Database) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := mongo.Connect(options.Client().ApplyURI(env.mongoURI))
	if err != nil {
		return err
	}
	defer func() { _ = client.Disconnect(ctx) }()
	return f(ctx, client.Database(env.database))
}

// expireLogins ends the ten minutes of the email's logins now.
func expireLogins(t *testing.T, email string) {
	t.Helper()
	if err := onDatabase(func(ctx context.Context, db *mongo.Database) error {
		_, err := db.Collection("login_requests").UpdateMany(ctx, bson.M{"email": email}, bson.M{"$set": bson.M{"expiresAt": time.Now().Add(-time.Second)}})
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// admin calls provisiond's panel routes the way the panel does.
func admin(t *testing.T, method, path string, body, out any) {
	t.Helper()
	askProvisiond(t, panelSecret, method, path, body, out)
}

// askProvisiond sends one request with the bearer secret and decodes its answer into out.
func askProvisiond(t *testing.T, bearer, method, path string, body, out any) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, "https://"+provisiondAPI+path, payload)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	// The panel pins the certificate through the token's fingerprint; here the token is not
	// what is under test.
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s %s: HTTP %d: %s", method, path, resp.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, raw)
		}
	}
}

type invite struct {
	ID    string
	Token string
}

// createInvite creates an invite as the panel does and returns the connection token a person
// would paste.
func createInvite(t *testing.T) invite {
	t.Helper()
	code := fmt.Sprintf("vpn_e2e%d", time.Now().UnixNano())
	sum := sha256.Sum256([]byte(code))
	label := t.Name()
	admin(t, http.MethodPost, "/admin/invites", map[string]any{
		"label":      label,
		"kind":       "individual",
		"token_hash": hex.EncodeToString(sum[:]),
		"prefix":     code[:8],
		"created_by": "e2e",
	}, nil)

	var list struct {
		Invites []struct{ ID, Label string }
	}
	admin(t, http.MethodGet, "/admin/invites", nil, &list)
	for _, inv := range list.Invites {
		if inv.Label == label {
			token := connectiontoken.Token{Server: "https://" + provisiondAPI, Fingerprint: env.fingerprint, Invite: code}
			return invite{ID: inv.ID, Token: token.String()}
		}
	}
	t.Fatalf("invite %q not listed", label)
	return invite{}
}

// createAccessKey creates an access key for one person as the panel does.
func createAccessKey(t *testing.T) string {
	t.Helper()
	var out struct{ Key string }
	admin(t, http.MethodPost, "/admin/access-keys", map[string]any{
		"label":       t.Name(),
		"kind":        "individual",
		"max_signups": 1,
		"created_by":  "e2e",
	}, &out)
	if out.Key == "" {
		t.Fatal("the access key came empty")
	}
	return out.Key
}

func serverPeers(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("wg", "show", serverIface, "peers").Output()
	if err != nil {
		t.Fatalf("wg show peers: %v", err)
	}
	return strings.Fields(string(out))
}

func isLeaseAddress(addr string) bool {
	a, err := netip.ParseAddr(addr)
	return err == nil && a != netip.MustParseAddr(serverAddr) && serverSubnet.Contains(a)
}

func netnsExists(name string) bool {
	out, _ := exec.Command("ip", "netns", "list").Output()
	for _, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 && fields[0] == name {
			return true
		}
	}
	return false
}

func waitFor(cond func() bool) error { return waitUntil(waitTimeout, cond) }

func waitUntil(timeout time.Duration, cond func() bool) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("timed out after %s", timeout)
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
