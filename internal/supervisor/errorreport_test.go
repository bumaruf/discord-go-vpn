package supervisor

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/discord"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport/errorreporttest"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
)

// reported runs steps and returns the reports with code that reach Sentry.
func reported(t *testing.T, code errorreport.Code, want int, sentryStatus int, steps ...step) []errorreporttest.Received {
	t.Helper()
	sentry := errorreporttest.New()
	t.Cleanup(sentry.Close)
	if sentryStatus == 0 {
		sentry.Close()
	}
	reports := errorreport.New(errorreport.Options{DSN: sentry.DSN(), Release: "v2.1.0", Dir: t.TempDir()})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go reports.Run(ctx)
	newHarness(t, Options{Reports: reports}, steps...).run()
	wait := 2 * time.Second
	if want == 0 {
		wait = 200 * time.Millisecond
	}
	return sentry.Wait(string(code), max(want, 1), wait)
}

func TestATunnelThatGivesUpIsReported(t *testing.T) {
	for name, c := range map[string]struct {
		step     step
		stepName string
		cause    string
	}{
		"no lease":          {step{profileErr: context.DeadlineExceeded}, "lease", "timeout"},
		"server at fault":   {step{profileErr: &profile.StatusError{StatusCode: http.StatusServiceUnavailable}}, "lease", "http 503"},
		"transport failing": {step{startErr: errStart}, "start", "other"},
		"no handshake":      {step{readyErr: errReady}, "ready", "other"},
	} {
		t.Run(name, func(t *testing.T) {
			got := reported(t, errorreport.TunnelGaveUp, 1, http.StatusOK, c.step, c.step, c.step, c.step)
			if len(got) != 1 || got[0].Event.Tags["step"] != c.stepName || got[0].Event.Tags["cause"] != c.cause {
				t.Errorf("received %+v, want one at %s for %s", got, c.stepName, c.cause)
			}
		})
	}
}

func TestATunnelThatRetriesIsNotReported(t *testing.T) {
	if got := reported(t, errorreport.TunnelGaveUp, 0, http.StatusOK, fail, fail, step{}); len(got) != 0 {
		t.Errorf("received %+v for a tunnel that came back in time", got)
	}
}

func TestWhatIsNoDefectIsNotReported(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusGone, http.StatusLocked, http.StatusTooManyRequests} {
		refused := step{profileErr: &profile.StatusError{StatusCode: status}}
		if got := reported(t, errorreport.TunnelGaveUp, 0, http.StatusOK, refused, refused, refused); len(got) != 0 {
			t.Errorf("a %d was reported: %+v", status, got)
		}
	}
	signedOut := step{profileErr: profile.SignedOut("esta conta está suspensa")}
	if got := reported(t, errorreport.TunnelGaveUp, 0, http.StatusOK, signedOut, signedOut, signedOut); len(got) != 0 {
		t.Errorf("a suspended account was reported: %+v", got)
	}
}

func TestADiscordThatDoesNotOpenIsReportedAndShown(t *testing.T) {
	sentry := errorreporttest.New()
	defer sentry.Close()
	reports := errorreport.New(errorreport.Options{DSN: sentry.DSN(), Release: "v2.1.0", Dir: t.TempDir()})
	h := newHarness(t, Options{Reports: reports}, step{openErr: errStart, drop: true}, fail)
	h.run()
	reports.Flush(t.Context())
	if got := sentry.Wait("discord_not_opened", 1, 0); len(got) != 1 {
		t.Errorf("received %+v, want one", got)
	}
	if len(h.probes) == 0 || h.probes[0].Warning != "não consegui abrir o Discord no túnel: start failed" {
		t.Errorf("statuses while up = %+v, want the reason", h.probes)
	}
}

func TestAComputerWithoutDiscordIsNoDefect(t *testing.T) {
	if got := reported(t, errorreport.DiscordNotOpened, 0, http.StatusOK, step{openErr: discord.ErrNotFound}); len(got) != 0 {
		t.Errorf("received %+v", got)
	}
}
