package store

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport/errorreporttest"
)

func TestWriterReportsADatabaseThatStaysDown(t *testing.T) {
	sentry := errorreporttest.New()
	defer sentry.Close()
	reports := errorreport.New(errorreport.Options{DSN: sentry.DSN(), Release: "abc", Dir: t.TempDir()})
	downFor := func(d time.Duration) {
		synctest.Test(t, func(t *testing.T) {
			st := &fakeMetrics{}
			st.setDown(true)
			w := NewWriter(st)
			w.ReportTo(reports)
			defer w.Close(context.Background())
			for start := time.Now(); time.Since(start) <= d; time.Sleep(5 * time.Second) {
				w.AddServerSample(time.Now(), 1, 2)
				synctest.Wait()
			}
			st.setDown(false)
		})
		reports.Flush(t.Context())
	}
	downFor(time.Minute)
	if n := len(sentry.Received()); n != 0 {
		t.Fatalf("reported a database down for a minute (%d events)", n)
	}
	downFor(6 * time.Minute)
	got := sentry.Received()
	if len(got) != 1 || got[0].Event.Tags["code"] != "database_writes" {
		t.Errorf("received %+v, want one database_writes", got)
	}
}
