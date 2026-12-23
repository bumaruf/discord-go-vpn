package sharelink

import (
	"testing"
	"time"
)

const (
	kB = 1 << 10
	mB = 1 << 20
)

// slowPage is a browser on a fake clock: a network, a disk and the time it takes to close the file.
// As site/public/share-link.js, it writes 4 MiB at a time. A network that
// is silent for long also loses the connection, which is not pace's to notice.
type slowPage struct {
	size int64
	// network and disk are bytes per second at a moment of the download.
	network, disk func(at time.Duration) int64
	closing       time.Duration
}

func always(rate int64) func(time.Duration) int64 { return func(time.Duration) int64 { return rate } }

func until(end time.Duration, rate int64) func(time.Duration) int64 {
	return func(at time.Duration) int64 {
		if at >= end {
			return 0
		}
		return rate
	}
}

// except is rate, but nothing for pause in every period.
func except(rate int64, period, pause time.Duration) func(time.Duration) int64 {
	return func(at time.Duration) int64 {
		if at%period >= period-pause {
			return 0
		}
		return rate
	}
}

// run returns when the download was taken for stalled, or zero when it finished.
func (s slowPage) run(t *testing.T) time.Duration {
	t.Helper()
	const block = 4 * mB
	start := time.Unix(0, 0)
	p := newPace(s.size, defaultLimits.stall, start)
	var delivered, written, writing, left int64
	var closed time.Duration
	for at := time.Second; at < 100*time.Hour; at += time.Second {
		delivered = min(delivered+s.network(at), written+window, s.size)
		if writing == 0 && (delivered-written >= block || delivered == s.size) {
			writing = min(block, delivered-written)
			left = writing
		}
		if left -= s.disk(at); left <= 0 {
			written, writing = written+writing, 0
		}
		if written == s.size {
			if closed++; closed*time.Second > s.closing {
				return 0
			}
		}
		now := start.Add(at)
		p.advanced(delivered, written, now)
		if p.stalled(now) {
			return at
		}
	}
	t.Fatal("the download never ended")
	return 0
}

func TestAnHonestSlowDownloadIsNeverCut(t *testing.T) {
	fast := always(20 * mB)
	for name, s := range map[string]slowPage{
		"2G at 40 kbit/s":                       {size: 30 * mB, network: always(5 * kB), disk: fast},
		"weak 3G, a minute dead of every three": {size: 100 * mB, network: except(12*kB, 3*time.Minute, time.Minute), disk: fast},
		"a small file on 2G":                    {size: 300 * kB, network: always(5 * kB), disk: fast},
		"a tail smaller than the least advance": {size: 4*mB + 100*kB, network: always(5 * kB), disk: fast},
		"a disk at 50 kB/s":                     {size: 200 * mB, network: fast, disk: always(50 * kB)},
		"a disk at 150 kB/s that also pauses":   {size: 200 * mB, network: fast, disk: except(150*kB, 4*time.Minute, 2*time.Minute)},
		"a disk that pauses for two minutes":    {size: 5 << 30, network: fast, disk: except(20*mB, 5*time.Minute, 2*time.Minute)},
		"everything pauses for two minutes":     {size: 5 << 30, network: except(5*mB, 10*time.Minute, 2*time.Minute), disk: except(20*mB, 10*time.Minute, 2*time.Minute)},
		"20 GB closed at 6 MB/s":                {size: 20 << 30, network: always(50 * mB), disk: always(50 * mB), closing: 57 * time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			if at := s.run(t); at != 0 {
				t.Errorf("cut after %s", at)
			}
		})
	}
}

func TestADownloadThatBarelyMovesEnds(t *testing.T) {
	fast := always(20 * mB)
	for name, c := range map[string]struct {
		page slowPage
		by   time.Duration
	}{
		"nothing leaves":               {slowPage{size: 100 * mB, network: always(0), disk: fast}, 4 * time.Minute},
		"a byte a second leaves":       {slowPage{size: 100 * mB, network: always(1), disk: fast}, 4 * time.Minute},
		"1 kB a second leaves":         {slowPage{size: 100 * mB, network: always(kB), disk: fast}, 4 * time.Minute},
		"nothing is written":           {slowPage{size: 100 * mB, network: fast, disk: always(0)}, 4 * time.Minute},
		"a small file never written":   {slowPage{size: 10, network: fast, disk: always(0)}, 4 * time.Minute},
		"a small file never closed":    {slowPage{size: 10, network: fast, disk: fast, closing: time.Hour}, 4 * time.Minute},
		"an empty file never closed":   {slowPage{size: 0, network: fast, disk: fast, closing: time.Hour}, 4 * time.Minute},
		"it moves well and then stops": {slowPage{size: 5 << 30, network: until(time.Hour, mB), disk: fast}, time.Hour + 4*time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			if at := c.page.run(t); at == 0 || at > c.by {
				t.Errorf("ended after %s, want it cut by %s", at, c.by)
			}
		})
	}
}

// Acks count by how far they advance, however often they come.
func TestSmallAcksDontHoldADownload(t *testing.T) {
	start := time.Unix(0, 0)
	p := newPace(100*mB, defaultLimits.stall, start)
	for i := range int64(600) {
		now := start.Add(time.Duration(i) * time.Second)
		p.advanced(window, i, now)
		if p.stalled(now) {
			return
		}
	}
	t.Error("the download was still going after 10 minutes")
}
