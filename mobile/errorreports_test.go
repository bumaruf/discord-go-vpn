//go:build linux

package mobile

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport/errorreporttest"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// reportTo starts the app as a release that reports to a fake Sentry.
func reportTo(t *testing.T, sentry *errorreporttest.Sentry) {
	t.Helper()
	dsn, version := errorreport.DSN, update.Version
	errorreport.DSN, update.Version = sentry.DSN(), "v2.1.0"
	t.Cleanup(func() { errorreport.DSN, update.Version, reports = dsn, version, nil })
	t.Setenv("XDG_CONFIG_HOME", "")
	if err := Init(t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

func TestAKotlinCrashIsReportedAfterTheNotice(t *testing.T) {
	sentry := errorreporttest.New()
	defer sentry.Close()
	reportTo(t, sentry)
	if err := saveSession(apiclient.Session{Server: "https://x", Token: "gvs_segredo", Account: apiclient.Account{ID: "conta1", Email: "bia@exemplo.com"}}); err != nil {
		t.Fatal(err)
	}
	if got := ErrorReports(); got != "not_told" {
		t.Errorf("before the notice the choice is %q", got)
	}
	ReportCrash("java.lang.IllegalStateException", "io.github.bumaruf.discordgovpn.Tunnel.start|Tunnel.kt|42\nandroid.os.Handler.dispatch|Handler.java|7\nbia@exemplo.com|x|y")
	time.Sleep(100 * time.Millisecond)
	if n := len(sentry.Received()); n != 0 {
		t.Fatalf("sent %d events before the notice", n)
	}

	if err := SetErrorReports(true); err != nil {
		t.Fatal(err)
	}
	got := sentry.Wait("crash", 1, 5*time.Second)
	if len(got) != 1 {
		t.Fatalf("received %d crashes, want 1", len(got))
	}
	e := got[0].Event
	if e.Tags["cause"] != "java.lang.IllegalStateException" || e.Tags["process"] != "android" || e.User["id"] != "conta1" || e.Level != "fatal" {
		t.Errorf("event = %+v", e)
	}
	frames := e.Exception.Values[0].Stacktrace.Frames
	if len(frames) != 2 || frames[1].Function != "io.github.bumaruf.discordgovpn.Tunnel.start" || frames[1].Filename != "Tunnel.kt" || frames[1].Line != 42 {
		t.Errorf("frames = %+v", frames)
	}
	if strings.Contains(got[0].Raw, "bia@") || strings.Contains(got[0].Raw, "gvs_") {
		t.Errorf("something private left:\n%s", got[0].Raw)
	}
	if ErrorReports() != "on" {
		t.Errorf("the choice is %q", ErrorReports())
	}
}

func TestAPhoneWithReportsOffSendsNothing(t *testing.T) {
	sentry := errorreporttest.New()
	defer sentry.Close()
	reportTo(t, sentry)
	if err := SetErrorReports(false); err != nil {
		t.Fatal(err)
	}
	ReportCrash("java.lang.Error", "")
	if got := sentry.Wait("crash", 1, 200*time.Millisecond); len(got) != 0 {
		t.Errorf("received %+v", got)
	}
}

func TestATunnelThatGivesUpOnThePhoneIsReported(t *testing.T) {
	sentry := errorreporttest.New()
	defer sentry.Close()
	reportTo(t, sentry)
	if err := SetErrorReports(true); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "x", http.StatusInternalServerError)
	}))
	defer srv.Close()
	if err := saveSession(apiclient.Session{Server: srv.URL, Token: "gvs_ok", Account: apiclient.Account{ID: "conta1"}}); err != nil {
		t.Fatal(err)
	}
	s, err := connectAccount("phone", newFakeHost())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	for range 3 {
		s.Reconnect()
		time.Sleep(50 * time.Millisecond)
	}
	got := sentry.Wait("tunnel_gave_up", 1, 10*time.Second)
	if len(got) != 1 || got[0].Event.Tags["cause"] != "http 500" {
		t.Errorf("received %+v", got)
	}
}

func TestADevelopmentAppHasNothingToChoose(t *testing.T) {
	if err := Init(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if got := ErrorReports(); got != "" {
		t.Errorf("the choice is %q", got)
	}
	ReportCrash("java.lang.Error", "")
}
