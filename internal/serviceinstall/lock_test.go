package serviceinstall

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// heldFor is a lock another process releases after d.
func heldFor(d time.Duration) func() (func(), error) {
	free := time.Now().Add(d)
	return func() (func(), error) {
		if time.Now().Before(free) {
			return nil, ErrLocked
		}
		return func() {}, nil
	}
}

func TestAcquireWaitsForTheHolder(t *testing.T) {
	for name, c := range map[string]struct {
		held       time.Duration
		wantWaited bool
		wantErr    error
	}{
		"free":                        {0, false, nil},
		"released in time":            {90 * time.Second, true, nil},
		"held by a process that hung": {time.Hour, true, ErrLocked},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				release, waited, err := Acquire(t.Context(), heldFor(c.held))
				if waited != c.wantWaited || !errors.Is(err, c.wantErr) || (release != nil) != (c.wantErr == nil) {
					t.Errorf("Acquire = release %v, waited %v, %v", release != nil, waited, err)
				}
			})
		})
	}
}

func TestAcquireGivesUpWhenCancelledOrBroken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, _, err := Acquire(ctx, heldFor(time.Hour)); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("cancelled: %v", err)
		}
		broken := errors.New("disk failure")
		if _, waited, err := Acquire(t.Context(), func() (func(), error) { return nil, broken }); waited || !errors.Is(err, broken) {
			t.Errorf("broken: waited %v, %v", waited, err)
		}
	})
}
