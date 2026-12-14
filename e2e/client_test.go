//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// client is one run of the real shade, as a person starts it with a pasted token, without a
// terminal, so it prints the plain screen.
type client struct {
	cmd     *exec.Cmd
	home    string
	out     *syncBuffer
	discord discordStub
	exited  chan struct{}
}

func startClient(t *testing.T, token string) *client {
	t.Helper()
	return startShade(t, t.TempDir(), "-token", token, "-no-update")
}

// next runs another shade command as the same person, with the same config folder.
func (c *client) next(t *testing.T, args ...string) *client {
	t.Helper()
	return startShade(t, c.home, args...)
}

// startShade runs shade with args, home as its home and config folder, and a Discord stand-in.
func startShade(t *testing.T, home string, args ...string) *client {
	t.Helper()
	return startShadeVia(t, home, nil, args...)
}

// startShadeVia runs shade as startShade does, through the command line in via, such as a
// pc's namespace.
func startShadeVia(t *testing.T, home string, via []string, args ...string) *client {
	t.Helper()
	c := &client{home: home, out: &syncBuffer{}, discord: newDiscordStub(t, home), exited: make(chan struct{})}

	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		args = append(args, "-discord", c.discord.path)
	}
	argv := append(append(via[:len(via):len(via)], filepath.Join(env.bin, "shade")), args...)
	c.cmd = exec.Command(argv[0], argv[1:]...)
	// A config folder of its own, so no saved token leaks between tests; no SUDO_USER, so
	// Discord opens as root and can write its record.
	c.cmd.Env = append(withoutSudo(os.Environ()),
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, "config"),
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
			t.Logf("shade output:\n%s", c.out.String())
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
		t.Fatalf("shade never printed %q", want)
	}
}

// stop is the person closing shade (Ctrl+C or closing the terminal).
func (c *client) stop(t *testing.T) {
	t.Helper()
	if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.exited:
	case <-time.After(waitTimeout):
		t.Fatal("shade did not exit after SIGTERM")
	}
}

func (c *client) exitCode(t *testing.T) int {
	t.Helper()
	return c.exitCodeWithin(t, waitTimeout)
}

func (c *client) exitCodeWithin(t *testing.T, timeout time.Duration) int {
	t.Helper()
	select {
	case <-c.exited:
		return c.cmd.ProcessState.ExitCode()
	case <-time.After(timeout):
		t.Fatal("shade did not exit")
		return 0
	}
}
