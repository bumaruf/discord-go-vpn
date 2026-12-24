package errorreport_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport/errorreporttest"
)

type device struct {
	sentry *errorreporttest.Sentry
	opts   errorreport.Options
	choice errorreport.Choice
	now    time.Time
}

func newDevice(t *testing.T) *device {
	t.Helper()
	d := &device{sentry: errorreporttest.New(), choice: errorreport.On, now: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)}
	t.Cleanup(d.sentry.Close)
	d.opts = errorreport.Options{
		DSN: d.sentry.DSN(), Release: "v2.1.0", Environment: "production", Process: "service", Dir: filepath.Join(t.TempDir(), "reports"),
		Choice: func() errorreport.Choice { return d.choice },
		Now:    func() time.Time { return d.now },
	}
	// Windows deletes no open file.
	t.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	return d
}

func (d *device) start() *errorreport.Reporter { return errorreport.New(d.opts) }

func TestAReportCarriesTheCodeAndTheTechnicalCause(t *testing.T) {
	d := newDevice(t)
	r := d.start()
	r.SetAccount("65f1a2b3c4d5e6f7a8b9c0d1")
	r.Report(errorreport.TunnelGaveUp, "lease", &url.Error{Op: "Post", URL: "https://203.0.113.9/lease", Err: syscall.ECONNREFUSED})
	r.Flush(t.Context())

	got := d.sentry.Received()
	if len(got) != 1 {
		t.Fatalf("received %d events, want 1", len(got))
	}
	e := got[0].Event
	if e.Tags["code"] != "tunnel_gave_up" || e.Tags["step"] != "lease" || e.Tags["cause"] != fmt.Sprintf("errno %d", int(syscall.ECONNREFUSED)) || e.Tags["process"] != "service" {
		t.Errorf("tags = %v", e.Tags)
	}
	if e.Release != "shade@2.1.0" || e.Environment != "production" || e.User["id"] != "65f1a2b3c4d5e6f7a8b9c0d1" {
		t.Errorf("release %q, environment %q, user %v", e.Release, e.Environment, e.User)
	}
	if e.SDK.Settings["infer_ip"] != "never" {
		t.Error("Sentry may still store the address the report came from")
	}
	if !strings.Contains(got[0].Auth, "sentry_key=public") || !strings.Contains(got[0].Auth, "sentry_version=7") {
		t.Errorf("auth = %q", got[0].Auth)
	}
}

func TestNothingAPersonWroteOrOwnsLeaves(t *testing.T) {
	d := newDevice(t)
	r := d.start()
	host, _ := os.Hostname()
	private := []string{"203.0.113.9", "bia@exemplo.com", "gvs_segredo", "/home/bia", "sala-da-bia", "fotos.zip"}
	r.Report(errorreport.DiscordNotOpened, "open", fmt.Errorf("sala-da-bia fotos.zip: %w", errors.Join(
		&net.OpError{Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.ParseIP("203.0.113.9"), Port: 443}, Err: errors.New("bia@exemplo.com gvs_segredo")},
		&os.PathError{Op: "open", Path: "/home/bia/.config", Err: errors.New("x")},
	)))
	r.Flush(t.Context())
	got := d.sentry.Received()
	if len(got) != 1 {
		t.Fatalf("received %d events, want 1", len(got))
	}
	for _, secret := range append(private, host) {
		if secret != "" && strings.Contains(strings.TrimPrefix(got[0].Raw, "Host"), secret) {
			t.Errorf("%q left in the report:\n%s", secret, got[0].Raw)
		}
	}
}

func TestTheSameErrorGoesOnceADay(t *testing.T) {
	d := newDevice(t)
	timeout := context.DeadlineExceeded
	r := d.start()
	for range 3 {
		r.Report(errorreport.TunnelGaveUp, "lease", timeout)
	}
	r.Report(errorreport.TunnelGaveUp, "ready", timeout)
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 2 {
		t.Fatalf("received %d events, want one for each step", n)
	}

	d.now = d.now.Add(23 * time.Hour)
	r = d.start()
	r.Report(errorreport.TunnelGaveUp, "lease", timeout)
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 2 {
		t.Fatalf("a restart sent it again the same day (%d events)", n)
	}

	d.now = d.now.Add(2 * time.Hour)
	r.Report(errorreport.TunnelGaveUp, "lease", timeout)
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 3 {
		t.Errorf("received %d events, want it again the day after", n)
	}
}

func TestReportsWaitForTheNoticeAndOffDeletesThem(t *testing.T) {
	d := newDevice(t)
	d.choice = errorreport.NotTold
	r := d.start()
	r.Report(errorreport.RoomsDown, "open", errors.New("x"))
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 0 {
		t.Fatalf("sent %d events before the person was told", n)
	}
	d.choice = errorreport.On
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 1 {
		t.Fatalf("received %d events after the notice, want the one waiting", n)
	}

	d.choice = errorreport.NotTold
	r.Report(errorreport.UpdateFailing, "download", errors.New("x"))
	d.choice = errorreport.Off
	r.Flush(t.Context())
	r.Report(errorreport.RoomsDown, "apply", errors.New("x"))
	d.choice = errorreport.On
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 1 {
		t.Errorf("received %d events, want nothing from before or during off", n)
	}
}

func TestTurningOffStopsWhatIsBeingSent(t *testing.T) {
	d := newDevice(t)
	d.choice = errorreport.NotTold
	r := d.start()
	for i := range 3 {
		r.Report(errorreport.TunnelGaveUp, fmt.Sprintf("step%d", i), errors.New("x"))
	}
	d.choice = errorreport.On
	d.sentry.OnReceive(func() { d.choice = errorreport.Off })
	r.Flush(t.Context())
	r.Flush(t.Context())
	d.choice = errorreport.On
	r.Report(errorreport.TunnelGaveUp, "step0", errors.New("x"))
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 1 {
		t.Errorf("received %d events, want only the one sent before turning off", n)
	}
}

func TestAReportSurvivesARestartAndNoInternet(t *testing.T) {
	for name, answer := range map[string]int{"down": http.StatusBadGateway, "full": http.StatusTooManyRequests} {
		t.Run(name, func(t *testing.T) {
			d := newDevice(t)
			d.sentry.Answer(answer, http.Header{"Retry-After": {"120"}})
			r := d.start()
			r.Report(errorreport.TunnelGaveUp, "lease", errors.New("x"))
			r.Flush(t.Context())
			d.sentry.Answer(http.StatusOK, nil)
			d.start().Flush(t.Context())
			if n := len(d.sentry.Received()); n != 1 {
				t.Errorf("received %d events, want the one that waited", n)
			}
		})
	}
}

func TestSentryIsLeftAloneWhileItAsks(t *testing.T) {
	d := newDevice(t)
	d.sentry.Answer(http.StatusTooManyRequests, http.Header{"Retry-After": {"120"}})
	r := d.start()
	r.Report(errorreport.TunnelGaveUp, "lease", errors.New("x"))
	r.Flush(t.Context())
	d.sentry.Answer(http.StatusOK, nil)
	d.now = d.now.Add(time.Minute)
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 0 {
		t.Fatal("sent again before Retry-After")
	}
	d.now = d.now.Add(2 * time.Minute)
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 1 {
		t.Errorf("received %d events after Retry-After, want 1", n)
	}
}

func TestARefusedReportIsNotKept(t *testing.T) {
	d := newDevice(t)
	d.sentry.Answer(http.StatusBadRequest, nil)
	r := d.start()
	r.Report(errorreport.TunnelGaveUp, "lease", errors.New("x"))
	r.Flush(t.Context())
	d.sentry.Answer(http.StatusOK, nil)
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 0 {
		t.Error("a report Sentry refused was sent again")
	}
}

func TestTheQueueIsBounded(t *testing.T) {
	d := newDevice(t)
	d.choice = errorreport.NotTold
	r := d.start()
	for i := range 60 {
		r.Report(errorreport.TunnelGaveUp, fmt.Sprintf("step%d", i), errors.New("x"))
	}
	d.choice = errorreport.On
	r.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 20 {
		t.Errorf("%d reports waited, want at most 20", n)
	}
}

// Without internet the tunnel fails too, and that is no defect.
func TestAFailureOfAComputerWithoutInternetIsDropped(t *testing.T) {
	site := httptest.NewServer(http.NotFoundHandler())
	d := newDevice(t)
	d.opts.Online = site.URL
	d.choice = errorreport.NotTold
	r := d.start()
	r.ReportOnline(errorreport.TunnelGaveUp, "lease", errors.New("x"))
	waiting := func(d *device) int {
		names, _ := filepath.Glob(filepath.Join(d.opts.Dir, "*.json"))
		return len(names)
	}
	for deadline := time.Now().Add(2 * time.Second); waiting(d) == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("nothing was kept with internet")
		}
	}
	if n := d.sentry.Requests(); n != 0 {
		t.Fatalf("Sentry got %d requests before the person was told", n)
	}

	offline := newDevice(t)
	site.Close()
	offline.opts.Online = site.URL
	offline.choice = errorreport.NotTold
	r = offline.start()
	r.ReportOnline(errorreport.TunnelGaveUp, "lease", errors.New("x"))
	time.Sleep(200 * time.Millisecond)
	if n := waiting(offline); n != 0 {
		t.Errorf("kept %d", n)
	}
}

func TestTheChoiceIsKept(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", os.Getenv("XDG_CONFIG_HOME"))
	if got := errorreport.SavedChoice(); got != errorreport.NotTold {
		t.Errorf("a computer where nobody was told has %q", got)
	}
	for _, choice := range []errorreport.Choice{errorreport.Off, errorreport.On} {
		if err := errorreport.SaveChoice(choice); err != nil {
			t.Fatal(err)
		}
		if got := errorreport.SavedChoice(); got != choice {
			t.Errorf("saved %q, read %q", choice, got)
		}
	}
	if got := errorreport.ParseChoice("whatever"); got != errorreport.NotTold {
		t.Errorf("an unknown choice reads as %q", got)
	}
}

func TestADevelopmentBuildReportsNothing(t *testing.T) {
	d := newDevice(t)
	for _, opts := range []errorreport.Options{{Release: "v1.0.0", Dir: d.opts.Dir}, {DSN: d.sentry.DSN(), Release: "dev", Dir: d.opts.Dir}} {
		r := errorreport.New(opts)
		if r != nil {
			t.Errorf("New(%+v) reports", opts)
		}
		r.Report(errorreport.TunnelGaveUp, "lease", errors.New("x"))
		r.ReportOnline(errorreport.TunnelGaveUp, "lease", errors.New("x"))
		r.ChoiceChanged()
		r.CatchCrashes()
		r.SetAccount("a")
		r.Flush(t.Context())
		r.Run(t.Context())
	}
}

func TestCause(t *testing.T) {
	exiting := exec.Command(os.Args[0], "-test.run=^TestCrash$")
	exiting.Env = append(os.Environ(), "CRASH=exit")
	exit := exiting.Run()
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"none", nil, ""},
		{"timeout", fmt.Errorf("lendo: %w", context.DeadlineExceeded), "timeout"},
		{"dns", &net.DNSError{Name: "vpn.exemplo.com", IsNotFound: true}, "dns not found"},
		{"exit code", fmt.Errorf("ip netns: %w", exit), "exit 4"},
		{"no command", &exec.Error{Name: "/home/bia/ip", Err: exec.ErrNotFound}, "command not found"},
		{"names itself", fmt.Errorf("x: %w", statusError{}), "http 503"},
		{"the first known of several", errors.Join(errors.New("x"), syscall.Errno(13)), "errno 13"},
		{"only text", errors.New("203.0.113.9 sumiu"), "other"},
		{"only a type", fmt.Errorf("x: %w", oddError{}), "errorreport_test.oddError"},
	} {
		if got := errorreport.Cause(c.err); got != c.want {
			t.Errorf("%s: Cause = %q, want %q", c.name, got, c.want)
		}
	}
}

type statusError struct{}

func (statusError) Error() string       { return "o servidor respondeu" }
func (statusError) ReportCause() string { return "http 503" }

type oddError struct{}

func (oddError) Error() string { return "/home/bia" }

// quit has the runtime die of a signal; nil on Windows, which has none.
var quit func()

// TestCrash runs this test binary again, which crashes, and starts once more after it.
func TestCrash(t *testing.T) {
	if how := os.Getenv("CRASH"); how != "" {
		if how == "exit" {
			os.Exit(4)
		}
		r := errorreport.New(errorreport.Options{DSN: os.Getenv("CRASH_DSN"), Release: "v2.1.0", Process: "service", Dir: os.Getenv("CRASH_DIR")})
		r.SetAccount("conta1")
		r.CatchCrashes()
		done := make(chan struct{})
		go crash(how)
		<-done
	}
	causes := map[string]string{
		"panic": "panic", "nil": "nil pointer dereference", "index": "index out of range", "map": "fatal error",
	}
	if quit != nil {
		causes["quit"] = "signal"
	}
	for how, cause := range causes {
		t.Run(how, func(t *testing.T) {
			d := newDevice(t)
			cmd := exec.Command(os.Args[0], "-test.run=^TestCrash$")
			cmd.Env = append(os.Environ(), "CRASH="+how, "CRASH_DSN="+d.sentry.DSN(), "CRASH_DIR="+d.opts.Dir)
			if out, err := cmd.CombinedOutput(); err == nil {
				t.Fatalf("it didn't crash:\n%s", out)
			}
			if n := len(d.sentry.Received()); n != 0 {
				t.Fatalf("sent %d events while crashing", n)
			}
			d.opts.Release = "v2.2.0" // an update came in between
			r := d.start()
			r.CatchCrashes()
			r.Flush(t.Context())
			got := d.sentry.Received()
			if len(got) != 1 {
				t.Fatalf("received %d events after the crash, want 1", len(got))
			}
			e := got[0].Event
			if e.Release != "shade@2.1.0" {
				t.Errorf("release = %q, want the one that crashed", e.Release)
			}
			if e.Level != "fatal" || e.Tags["code"] != "crash" || e.Tags["cause"] != cause || e.User["id"] != "conta1" {
				t.Errorf("level %q, tags %v, user %v", e.Level, e.Tags, e.User)
			}
			frames := e.Exception.Values[0].Stacktrace.Frames
			if len(frames) == 0 {
				t.Fatal("no stack")
			}
			found := how == "quit" // the signal lands on any goroutine
			for _, f := range frames {
				if strings.Contains(f.Function, "errorreport_test.crash") && f.Filename == "errorreport_test.go" && f.Line > 0 {
					found = true
				}
			}
			if !found {
				t.Errorf("the stack doesn't name crash: %+v", frames)
			}
			if home, _ := os.UserHomeDir(); strings.Contains(got[0].Raw, "bia@exemplo.com") || strings.Contains(got[0].Raw, home) {
				t.Errorf("the panic's message or a path left:\n%s", got[0].Raw)
			}
			r.CatchCrashes()
			r.Flush(t.Context())
			if n := len(d.sentry.Received()); n != 1 {
				t.Errorf("the crash was sent %d times", n)
			}
		})
	}
}

//go:noinline
func crash(how string) {
	switch how {
	case "panic":
		panic("bia@exemplo.com\n\ngoroutine 1 [running]:\nbia@exemplo.com(...)\n\t/home/bia/x.go:1 +0x1")
	case "nil":
		var p *device
		p.now = time.Now()
	case "index":
		var s []int
		_ = s[len(how)]
	case "quit":
		quit()
		select {}
	case "map":
		m := map[int]int{}
		for i := range 8 {
			go func() {
				for {
					m[i]++
				}
			}()
		}
		for {
			m[9]++
		}
	}
}

func TestAPanicTheCallerSurvives(t *testing.T) {
	d := newDevice(t)
	r := d.start()
	func() {
		defer func() { r.Panic("route", recover()) }()
		crash("nil")
	}()
	r.Flush(t.Context())
	got := d.sentry.Received()
	if len(got) != 1 || got[0].Event.Tags["code"] != "panic" || got[0].Event.Tags["step"] != "route" || got[0].Event.Tags["cause"] != "nil pointer dereference" {
		t.Fatalf("received %+v", got)
	}
	frames := got[0].Event.Exception.Values[0].Stacktrace.Frames
	if last := frames[len(frames)-1]; !strings.HasSuffix(last.Function, ".crash") {
		t.Errorf("the newest frame is %q, want where it panicked", last.Function)
	}
}

func TestAnOutageIsReportedOnceItLasts(t *testing.T) {
	d := newDevice(t)
	o := &errorreport.Outage{Reporter: d.start(), Code: errorreport.DatabaseWrites, After: time.Minute}
	fail := errors.New("x")
	o.Observe(d.now, fail)
	o.Observe(d.now.Add(30*time.Second), nil)
	o.Observe(d.now.Add(50*time.Second), fail)
	o.Observe(d.now.Add(100*time.Second), fail)
	o.Reporter.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 0 {
		t.Fatal("reported a failure that recovered in between")
	}
	o.Observe(d.now.Add(111*time.Second), fail)
	o.Reporter.Flush(t.Context())
	if n := len(d.sentry.Received()); n != 1 {
		t.Errorf("received %d events, want 1", n)
	}
}
