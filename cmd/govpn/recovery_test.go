package main

import (
	"errors"
	"testing"
	"time"
)

type fakeRecovery struct {
	delays      []time.Duration
	reset       time.Duration
	exitCodes   bool
	restartsErr error
}

func (f *fakeRecovery) restartAfter(delays []time.Duration, reset time.Duration) error {
	f.delays, f.reset = delays, reset
	return f.restartsErr
}

func (f *fakeRecovery) countExitCodes() error {
	f.exitCodes = true
	return nil
}

func TestTheServiceRestartsAfterAnUpdate(t *testing.T) {
	// v1.1.3 registered the service without the exit codes, and stayed stopped after updating.
	f := &fakeRecovery{}
	if err := restartOnFailure(f); err != nil || !f.exitCodes || len(f.delays) == 0 {
		t.Fatalf("restartOnFailure = %v with %+v, want restarts that count exit codes", err, f)
	}
	if serviceExit(true, nil) == 0 {
		t.Error("an update exits with 0, which the SCM never restarts")
	}
	if serviceExit(false, errors.New("the pipe is taken")) == 0 {
		t.Error("a failure exits with 0, which the SCM never restarts")
	}
	if code := serviceExit(false, nil); code != 0 {
		t.Errorf("a stop exits with %d, which the SCM would undo", code)
	}
}

func TestOneRecoverySettingFailingKeepsTheOther(t *testing.T) {
	f := &fakeRecovery{restartsErr: errors.New("access denied")}
	if err := restartOnFailure(f); !errors.Is(err, f.restartsErr) || !f.exitCodes {
		t.Errorf("restartOnFailure = %v, exit codes %v; want the error and the exit codes still set", err, f.exitCodes)
	}
}

// The SCM repeats the last delay for as long as the service fails.
func TestAFailingServiceBacksOff(t *testing.T) {
	f := &fakeRecovery{}
	_ = restartOnFailure(f)
	for i := 1; i < len(f.delays); i++ {
		if f.delays[i] <= f.delays[i-1] {
			t.Errorf("delay %d is %v after %v", i+1, f.delays[i], f.delays[i-1])
		}
	}
	last := f.delays[len(f.delays)-1]
	if last < 30*time.Second {
		t.Errorf("a service that keeps failing restarts every %v", last)
	}
	if f.reset < time.Hour {
		t.Errorf("the count resets after %v, which starts the delays over", f.reset)
	}
}
