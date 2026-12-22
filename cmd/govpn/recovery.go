package main

import (
	"errors"
	"time"
)

// The codes the Windows service exits with. Any but exitStopped has the SCM start it again
// (restartOnFailure), so only a stop that was asked for, or nothing left to do, exits with that.
const (
	exitStopped = 0
	exitFailed  = 1
	exitUpdated = 3 // the new binary is in place
)

func serviceExit(updated bool, err error) int {
	switch {
	case err != nil:
		return exitFailed
	case updated:
		return exitUpdated
	}
	return exitStopped
}

// restartDelays are the waits before the first restart, the second and so on; the SCM repeats
// the last one, and starts over after restartReset without a failure.
var restartDelays = []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second}

const restartReset = 24 * time.Hour

// recovery is a registered service's failure settings in the SCM.
type recovery interface {
	restartAfter(delays []time.Duration, reset time.Duration) error
	// countExitCodes makes a nonzero exit a failure; by default only a crash is one.
	countExitCodes() error
}

func restartOnFailure(r recovery) error {
	return errors.Join(r.restartAfter(restartDelays, restartReset), r.countExitCodes())
}
