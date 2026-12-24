//go:build e2e

package e2e

import (
	"crypto/tls"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport/errorreporttest"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

func startSentry(t *testing.T) *errorreporttest.Sentry {
	t.Helper()
	sentry := errorreporttest.New()
	t.Cleanup(sentry.Close)
	return sentry
}

// buildReporting is the client as a release that reports to sentry.
func buildReporting(t *testing.T, sentry *errorreporttest.Sentry) string {
	t.Helper()
	release := startRelease(t)
	release.pace = " -X github.com/bumaruf/discord-go-vpn/internal/errorreport.DSN=" + sentry.DSN()
	return buildRelease(t, release, "v9.8.0")
}

func chooseReports(t *testing.T, app *controlClient, choice errorreport.Choice) {
	t.Helper()
	app.send(t, control.Request{Op: control.OpErrorReports, ErrorReports: choice})
	app.waitEvent(t, "the choice saved", func(e control.Event) bool { return e.ErrorReports != nil && e.ErrorReports.Choice == choice })
}

func assertNothingPrivate(t *testing.T, r errorreporttest.Received, private ...string) {
	t.Helper()
	host, _ := os.Hostname()
	for _, secret := range append(private, host, "127.0.0.1", "10.9.0.", os.TempDir()) {
		if secret != "" && strings.Contains(r.Raw, secret) {
			t.Errorf("%q left in the report:\n%s", secret, r.Raw)
		}
	}
}

func TestADiscordThatDoesNotOpenIsReportedOnceThePersonWasTold(t *testing.T) {
	const email = "relata@e2e.test"
	sentry := startSentry(t)
	session := signUp(t, email).sessionToken(t)
	s := startServiceFrom(t, buildReporting(t, sentry))
	writeFile(t, s.discord.path, "#!/bin/sh\necho "+email+" >&2\nexit 3\n", 0o755)
	app := dialService(t)
	account := lent(session)
	account.Account = "conta-e2e"
	app.send(t, control.Request{Op: control.OpConnect, Account: account})
	app.waitEvent(t, "a tunnel without Discord", func(e control.Event) bool {
		return e.Status != nil && e.Status.State == supervisor.StateHealthy && !e.Status.DiscordTunneled
	})
	if got := sentry.Wait("discord_not_opened", 1, 2*time.Second); len(got) != 0 {
		t.Fatalf("sent %d reports before the person was told", len(got))
	}

	chooseReports(t, app, errorreport.On)
	got := sentry.Wait("discord_not_opened", 1, waitTimeout)
	if len(got) != 1 {
		t.Fatalf("received %d reports, want 1", len(got))
	}
	e := got[0].Event
	if e.Tags["cause"] != "exit 3" || e.Release != "shade@9.8.0" || e.User["id"] != "conta-e2e" {
		t.Errorf("event = %+v", e)
	}
	assertNothingPrivate(t, got[0], email, session, s.home)
}

func TestACrashOfTheServiceIsReportedByTheNext(t *testing.T) {
	for _, c := range []struct {
		choice errorreport.Choice
		want   int
	}{{errorreport.On, 1}, {errorreport.Off, 0}} {
		t.Run(string(c.choice), func(t *testing.T) {
			sentry := startSentry(t)
			bin := buildReporting(t, sentry)
			s := startServiceFrom(t, bin)
			chooseReports(t, dialService(t), c.choice)
			// The runtime dies of it as of its own faults, writing every stack.
			if err := s.cmd.Process.Signal(syscall.SIGQUIT); err != nil {
				t.Fatal(err)
			}
			<-s.exited

			startServiceIn(t, bin, s.home)
			wait := waitTimeout
			if c.want == 0 {
				wait = 3 * time.Second
			}
			got := sentry.Wait("crash", 1, wait)
			if len(got) != c.want {
				t.Fatalf("received %d crashes, want %d", len(got), c.want)
			}
			if c.want > 0 {
				if len(got[0].Event.Exception.Values[0].Stacktrace.Frames) == 0 {
					t.Error("the crash has no stack")
				}
				assertNothingPrivate(t, got[0], s.home)
			}
		})
	}
}

func TestAServerThatCannotStartReportsIt(t *testing.T) {
	sentry := startSentry(t)
	state := t.TempDir()
	cmd := exec.Command(filepath.Join(env.bin, "provisiond"), "-interface", "nowhere0", "-endpoint", "127.0.0.1:1",
		"-cert", filepath.Join(state, "c"), "-key", filepath.Join(state, "k"), "-error-reports", filepath.Join(state, "reports"))
	cmd.Env = append(os.Environ(), "MONGODB_URI="+env.mongoURI, "SENTRY_DSN="+sentry.DSN(), "SENTRY_ENVIRONMENT=e2e", "PROVISIOND_TAG=abc123")
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("it started without its interface:\n%s", out)
	}
	got := sentry.Wait("server_start", 1, 0)
	if len(got) != 1 {
		t.Fatalf("received %d reports, want 1", len(got))
	}
	if e := got[0].Event; e.Tags["step"] != "wireguard" || e.Environment != "e2e" || e.Release != "shade@abc123" {
		t.Errorf("event = %+v", e)
	}
	assertNothingPrivate(t, got[0], "nowhere0", env.mongoURI)
}

// What the uptime monitor asks, through Caddy's place.
func TestThePublicHealthAnswers(t *testing.T) {
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	res, err := client.Get("https://" + publicAPI + "/v2/health")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("answered %d", res.StatusCode)
	}
}
