//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// discordScript stands in for Discord: named Discord, so the client's pkill -x finds it, and
// never exec'ing, so it keeps the name. It records its pid, the namespace it was opened in and
// the source address the gateway saw, then idles like the app.
const discordScript = `#!/bin/sh
out="$E2E_DISCORD_DIR/$(date +%s%N)"
ns=$(ip netns identify $$)
source=$(curl -s -m 5 http://` + serverAddr + `:` + gatewayPort + `/)
printf 'pid=%s ns=%s source=%s\n' "$$" "$ns" "$source" > "$out.tmp" && mv "$out.tmp" "$out"
while :; do sleep 1; done
`

// client is one run of the real govpn, as a person starts it with a pasted token, without a
// terminal, so it prints the plain screen.
type client struct {
	cmd     *exec.Cmd
	home    string
	out     *syncBuffer
	discord string // where each Discord opened leaves its record
	exited  chan struct{}
}

func startClient(t *testing.T, token string) *client {
	t.Helper()
	return startGovpn(t, t.TempDir(), "-token", token, "-no-update")
}

// next runs another govpn command as the same person, with the same config folder.
func (c *client) next(t *testing.T, args ...string) *client {
	t.Helper()
	return startGovpn(t, c.home, args...)
}

// startGovpn runs govpn with args, home as its home and config folder, and a Discord stand-in.
func startGovpn(t *testing.T, home string, args ...string) *client {
	t.Helper()
	dir := home
	c := &client{home: home, out: &syncBuffer{}, discord: filepath.Join(dir, "discord"), exited: make(chan struct{})}
	if err := os.MkdirAll(c.discord, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(dir, "Discord")
	if err := os.WriteFile(stub, []byte(discordScript), 0o755); err != nil {
		t.Fatal(err)
	}

	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		args = append(args, "-discord", stub)
	}
	c.cmd = exec.Command(filepath.Join(env.bin, "govpn"), args...)
	// A config folder of its own, so no saved token leaks between tests; no SUDO_USER, so
	// Discord opens as root and can write its record.
	c.cmd.Env = append(withoutSudo(os.Environ()),
		"HOME="+dir,
		"XDG_CONFIG_HOME="+filepath.Join(dir, "config"),
		"E2E_DISCORD_DIR="+c.discord,
		// The client trusts /v2's certificate through the system pool, as it trusts Caddy's.
		"SSL_CERT_FILE="+env.publicCA,
	)
	c.cmd.Stdout, c.cmd.Stderr = c.out, c.out
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = c.cmd.Wait(); close(c.exited) }()
	t.Cleanup(func() {
		_ = c.cmd.Process.Kill()
		<-c.exited
		_ = exec.Command("pkill", "-9", "-x", "Discord").Run()
		if t.Failed() {
			t.Logf("govpn output:\n%s", c.out.String())
		}
	})
	return c
}

func withoutSudo(environ []string) []string {
	kept := environ[:0:0]
	for _, kv := range environ {
		if !strings.HasPrefix(kv, "SUDO_") {
			kept = append(kept, kv)
		}
	}
	return kept
}

func (c *client) waitOutput(t *testing.T, want string) {
	t.Helper()
	if err := waitFor(func() bool { return strings.Contains(c.out.String(), want) }); err != nil {
		t.Fatalf("govpn never printed %q", want)
	}
}

type discordRun struct {
	pid    int
	ns     string
	source string // as the gateway saw it; empty when it was unreachable
}

func (r discordRun) alive() bool {
	return syscall.Kill(r.pid, 0) == nil
}

// discordRuns returns what each Discord the client opened recorded, oldest first.
func (c *client) discordRuns(t *testing.T) []discordRun {
	t.Helper()
	entries, err := os.ReadDir(c.discord)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".tmp") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	runs := make([]discordRun, 0, len(names))
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(c.discord, name))
		if err != nil {
			t.Fatal(err)
		}
		fields := map[string]string{}
		for _, kv := range strings.Fields(string(raw)) {
			k, v, _ := strings.Cut(kv, "=")
			fields[k] = v
		}
		pid, err := strconv.Atoi(fields["pid"])
		if err != nil {
			t.Fatalf("Discord record %q: %v", raw, err)
		}
		runs = append(runs, discordRun{pid: pid, ns: fields["ns"], source: fields["source"]})
	}
	return runs
}

func (c *client) waitDiscordRuns(t *testing.T, n int) []discordRun {
	t.Helper()
	var runs []discordRun
	if err := waitFor(func() bool { runs = c.discordRuns(t); return len(runs) >= n }); err != nil {
		t.Fatalf("Discord opened %d times, want %d: %+v", len(runs), n, runs)
	}
	return runs
}

// stop is the person closing govpn (Ctrl+C or closing the terminal).
func (c *client) stop(t *testing.T) {
	t.Helper()
	if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.exited:
	case <-time.After(waitTimeout):
		t.Fatal("govpn did not exit after SIGTERM")
	}
}

func (c *client) exitCode(t *testing.T) int {
	t.Helper()
	select {
	case <-c.exited:
		return c.cmd.ProcessState.ExitCode()
	case <-time.After(waitTimeout):
		t.Fatal("govpn did not exit")
		return 0
	}
}
