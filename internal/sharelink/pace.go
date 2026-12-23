package sharelink

import "time"

const (
	// leastAdvance is how much a download has to advance within limits.stall, in bytes sent plus bytes
	// written: about 3 kB/s while only one of them moves, a fraction of what a weak 3G signal gives.
	// Arrival in site/public/share-link.js follows both numbers.
	leastAdvance = 512 << 10
	// closingPace is the bytes per second a browser on a slow disk checks when closing the file.
	closingPace = 5 << 20
)

// pace notices a download that barely advances. What left for the browser and what it wrote count
// together, since either may be all that moves: a slow network fills a 4 MiB block for minutes
// before the first ack, and a slow disk stops the network at the window.
type pace struct {
	size  int64
	stall time.Duration

	// mark is how far the download was at since, the last time it had advanced enough.
	mark  int64
	since time.Time
	// allWritten: only closing the file is left.
	allWritten bool
}

func newPace(size int64, stall time.Duration, now time.Time) *pace {
	return &pace{size: size, stall: stall, since: now, allWritten: size == 0}
}

func (p *pace) advanced(delivered, written int64, now time.Time) {
	total := delivered + written
	completed := !p.allWritten && written == p.size
	if completed || total-p.mark >= leastAdvance {
		p.mark, p.since, p.allWritten = total, now, written == p.size
	}
}

// stalled reports a download that is out of time. Closing takes longer the larger the file.
func (p *pace) stalled(now time.Time) bool {
	limit := p.stall
	if p.allWritten {
		limit += time.Duration(p.size / closingPace * int64(time.Second))
	}
	return now.Sub(p.since) > limit
}
