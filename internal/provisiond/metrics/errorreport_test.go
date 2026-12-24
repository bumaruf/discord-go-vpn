package metrics

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport/errorreporttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/config"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/lease"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard/wireguardtest"
)

func TestCollectorReportsAnInterfaceItCannotRead(t *testing.T) {
	for seconds, want := range map[int]int{20: 0, 40: 1} {
		if got := reportsAfter(t, seconds); len(got) != want || want > 0 && got[0].Event.Tags["code"] != "wireguard_read" {
			t.Errorf("after %d s unreadable: received %+v, want %d", seconds, got, want)
		}
	}
}

func reportsAfter(t *testing.T, seconds int) []errorreporttest.Received {
	t.Helper()
	sentry := errorreporttest.New()
	defer sentry.Close()
	reports := errorreport.New(errorreport.Options{DSN: sentry.DSN(), Release: "abc", Dir: t.TempDir()})
	synctest.Test(t, func(t *testing.T) {
		wg := wireguardtest.NewFake()
		wg.DumpErr = errors.New("wg0: No such device")
		c := newTestCollector(wg, lease.NewRegistry(wg, config.DefaultWGSubnet, time.Now, 50))
		c.ReportTo(reports)
		for range seconds {
			c.measure(1)
			time.Sleep(time.Second)
		}
	})
	reports.Flush(t.Context())
	return sentry.Received()
}
