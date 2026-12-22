package servicemove

import (
	"context"
	"errors"
	"time"
)

// LockFile, in Program Files, is held by the process installing, moving or removing the service.
const LockFile = "Shade.lock"

// lockWait outlasts the slowest holder: an install that fails after every step's own wait.
const lockWait = 2 * time.Minute

var ErrLocked = errors.New("outra instalação do Shade ainda está em andamento; espere ela terminar e tente de novo")

// Acquire calls try until it stops answering ErrLocked, for up to lockWait. waited says
// another process held the lock meanwhile, so what the caller was about to do may be done.
func Acquire(ctx context.Context, try func() (release func(), err error)) (release func(), waited bool, err error) {
	for deadline := time.Now().Add(lockWait); ; waited = true {
		release, err = try()
		if !errors.Is(err, ErrLocked) || time.Now().After(deadline) {
			return release, waited, err
		}
		select {
		case <-ctx.Done():
			return nil, true, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}
