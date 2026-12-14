//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

// discordScript stands in for Discord: named Discord, so the client's pkill -x finds it; it
// records the namespace it was opened in and what the gateway answered, then idles like the app.
const discordScript = `#!/bin/sh
out="$E2E_DISCORD_DIR/$(date +%s%N)"
ns=$(ip netns identify $$)
body=$(curl -s -m 5 http://` + serverAddr + `:` + gatewayPort + `/)
printf 'ns=%s gateway=%s\n' "$ns" "$body" > "$out.tmp" && mv "$out.tmp" "$out"
exec sleep 600
`

// client is one run of the real govpn, as a person starts it with a pasted token, without a
// terminal, so it prints the plain screen.
type client struct {
	cmd     *exec.Cmd
	out     *syncBuffer
	discord string // where each Discord opened leaves its record
	exited  chan struct{}
}

func startClient(t *testing.T, token string) *client {
	t.Helper()
	dir := t.TempDir()
	c := &client{out: &syncBuffer{}, discord: filepath.Join(dir, "discord"), exited: make(chan struct{})}
	if err := os.MkdirAll(c.discord, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(dir, "Discord")
	if err := os.WriteFile(stub, []byte(discordScript), 0o755); err != nil {
		t.Fatal(err)
	}

	c.cmd = exec.Command(filepath.Join(env.bin, "govpn"), "-token", token, "-no-update", "-discord", stub)
	// A config folder of its own, so no saved token leaks between tests; no SUDO_USER, so
	// Discord opens as root and can write its record.
	c.cmd.Env = append(withoutSudo(os.Environ()),
		"HOME="+dir,
		"XDG_CONFIG_HOME="+filepath.Join(dir, "config"),
		"E2E_DISCORD_DIR="+c.discord,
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

// discordRuns returns what each Discord the client opened recorded, oldest first.
func (c *client) discordRuns(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(c.discord)
	if err != nil {
		t.Fatal(err)
	}
	var runs []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(c.discord, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		runs = append(runs, e.Name()+" "+strings.TrimSpace(string(raw)))
	}
	sort.Strings(runs)
	for i, r := range runs {
		_, runs[i], _ = strings.Cut(r, " ")
	}
	return runs
}

func (c *client) waitDiscordRuns(t *testing.T, n int) []string {
	t.Helper()
	var runs []string
	if err := waitFor(func() bool { runs = c.discordRuns(t); return len(runs) >= n }); err != nil {
		t.Fatalf("Discord opened %d times, want %d: %q", len(runs), n, runs)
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

func discordRecord(ns string) string {
	return fmt.Sprintf("ns=%s gateway=%s", ns, gatewayBody)
}
