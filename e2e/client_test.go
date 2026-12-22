//go:build e2e

package e2e

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// client is one click of a person in the window, run by appdriver over the app's own code,
// with home as their home and config folder.
type client struct {
	cmd    *exec.Cmd
	home   string
	out    *syncBuffer
	stdin  io.WriteCloser
	exited chan struct{}
}

// typeLine answers what the app asks for.
func (c *client) typeLine(t *testing.T, line string) {
	t.Helper()
	if _, err := io.WriteString(c.stdin, line+"\n"); err != nil {
		t.Fatal(err)
	}
}

// next runs another click as the same person, with the same config folder.
func (c *client) next(t *testing.T, args ...string) *client {
	t.Helper()
	return startApp(t, c.home, args...)
}

// close kills the app, which leaves the service's tunnels as they are.
func (c *client) close() {
	_ = c.cmd.Process.Kill()
	<-c.exited
}

func startApp(t *testing.T, home string, args ...string) *client {
	t.Helper()
	return startAppVia(t, home, nil, args...)
}

// startAppVia runs appdriver as startApp does, through the command line in via, such as a pc's
// namespace.
func startAppVia(t *testing.T, home string, via []string, args ...string) *client {
	t.Helper()
	c := &client{home: home, out: &syncBuffer{}, exited: make(chan struct{})}
	argv := append(append(via[:len(via):len(via)], filepath.Join(env.bin, "appdriver")), args...)
	c.cmd = exec.Command(argv[0], argv[1:]...)
	c.cmd.Env = append(withoutSudo(os.Environ()),
		"HOME="+home,
		"XDG_CONFIG_HOME="+configHome(home),
		// The app trusts /v2's certificate through the system pool, as it trusts Caddy's.
		"SSL_CERT_FILE="+env.publicCA,
	)
	c.cmd.Stdout, c.cmd.Stderr = c.out, c.out
	stdin, err := c.cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	c.stdin = stdin
	if err := c.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = c.cmd.Wait(); close(c.exited) }()
	t.Cleanup(func() {
		c.close()
		if t.Failed() {
			t.Logf("appdriver %s output:\n%s", args[0], c.out.String())
		}
	})
	return c
}

// configHome is the XDG_CONFIG_HOME each run under home gets, so nothing saved leaks between
// tests.
func configHome(home string) string { return filepath.Join(home, "config") }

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
		t.Fatalf("appdriver never printed %q", want)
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
		t.Fatal("appdriver did not exit")
		return 0
	}
}
