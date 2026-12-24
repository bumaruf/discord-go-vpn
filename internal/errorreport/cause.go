package errorreport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"syscall"
	"time"
)

// Causer is an error that names its own cause, in words that are the same for everyone.
type Causer interface{ ReportCause() string }

// Cause is what kind of failure err is, without any of its text.
func Cause(err error) string {
	if err == nil {
		return ""
	}
	if cause := known(err); cause != "" {
		return cause
	}
	return typeName(err)
}

// known is the first cause in err's tree with a name, outermost first.
func known(err error) string {
	switch e := err.(type) {
	case Causer:
		return e.ReportCause()
	case *net.DNSError:
		switch {
		case e.IsNotFound:
			return "dns not found"
		case e.IsTimeout:
			return "dns timeout"
		}
		return "dns"
	case *exec.ExitError:
		return fmt.Sprintf("exit %d", e.ExitCode())
	case interface{ Timeout() bool }:
		if e.Timeout() {
			return "timeout"
		}
	}
	if errno, ok := err.(syscall.Errno); ok {
		return fmt.Sprintf("errno %d", int(errno))
	}
	switch err {
	case context.Canceled:
		return "canceled"
	case exec.ErrNotFound:
		return "command not found"
	case io.EOF, io.ErrUnexpectedEOF:
		return "eof"
	}
	for _, inner := range unwrap(err) {
		if cause := known(inner); cause != "" {
			return cause
		}
	}
	return ""
}

func unwrap(err error) []error {
	switch e := err.(type) {
	case interface{ Unwrap() error }:
		if inner := e.Unwrap(); inner != nil {
			return []error{inner}
		}
	case interface{ Unwrap() []error }:
		return e.Unwrap()
	}
	return nil
}

// textTypes hold nothing but text, so their name says nothing.
var textTypes = map[string]bool{
	fmt.Sprintf("%T", errors.New("")):           true,
	fmt.Sprintf("%T", fmt.Errorf("%w", io.EOF)): true,
}

// typeName is the innermost error's Go type, which is code and so the same for everyone.
func typeName(err error) string {
	for {
		inner := unwrap(err)
		if len(inner) == 0 {
			break
		}
		err = inner[0]
	}
	if name := fmt.Sprintf("%T", err); !textTypes[name] {
		return name
	}
	return "other"
}

// Outage reports a failure only once it lasted After without a success in between. Its caller
// takes turns.
type Outage struct {
	Reporter *Reporter
	Code     Code
	Step     string
	After    time.Duration

	since time.Time
}

// Observe takes the outcome of one more try.
func (o *Outage) Observe(now time.Time, err error) {
	switch {
	case err == nil:
		o.since = time.Time{}
	case o.since.IsZero():
		o.since = now
	case now.Sub(o.since) >= o.After:
		o.Reporter.Report(o.Code, o.Step, err)
	}
}
