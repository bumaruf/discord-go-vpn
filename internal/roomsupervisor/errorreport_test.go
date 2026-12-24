package roomsupervisor

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport/errorreporttest"
)

func TestARoomInterfaceThatNeverComesUpIsReported(t *testing.T) {
	for failures, want := range map[int]int{2: 0, 3: 1} {
		sentry := errorreporttest.New()
		reports := errorreport.New(errorreport.Options{DSN: sentry.DSN(), Release: "v2.1.0", Dir: t.TempDir()})
		ctx, cancel := context.WithCancel(t.Context())
		tries := 0
		sup := New(Options{API: &fakeAPI{}, Reports: reports, Open: func() (Interface, error) {
			if tries++; tries == failures {
				cancel()
			}
			return nil, errors.New("shade0: x")
		}})
		sup.after = func(time.Duration) <-chan time.Time {
			ch := make(chan time.Time, 1)
			ch <- time.Time{}
			return ch
		}
		_ = sup.Run(ctx)
		reports.Flush(t.Context())
		got := sentry.Wait("rooms_down", want, 0)
		if len(got) != want || want > 0 && got[0].Event.Tags["step"] != "open" {
			t.Errorf("after %d failures: received %+v, want %d", failures, got, want)
		}
		cancel()
		sentry.Close()
	}
}
