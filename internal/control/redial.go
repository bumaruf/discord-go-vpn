package control

import (
	"context"
	"errors"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/startup"
)

// relaunchWait covers the service manager starting the updated service: systemd at once, the
// SCM after its first recovery delay.
var (
	relaunchWait  = 2 * time.Minute
	redialEvery   = 500 * time.Millisecond
	maxRelaunches = 3
)

// AttachKeepingToken is AttachWithToken that outlives an update: a service that relaunches into
// a newer release before it reads the token is dialed again until the new one answers, and the
// token goes to it. It returns the connection the session runs on, which replaces conn.
func AttachKeepingToken(ctx context.Context, conn *Conn, dial func() (*Conn, error), r startup.Reporter, token string) (*Conn, *Remote, *Session, error) {
	for relaunches := 0; ; relaunches++ {
		rm, sess, err := AttachWithToken(conn, r, token)
		relaunched := err == nil && sess.Restart != ""
		droppedWhileExiting := relaunches > 0 && errors.Is(err, ErrStopped)
		if token == "" || relaunches == maxRelaunches || !relaunched && !droppedWhileExiting {
			return conn, rm, sess, err
		}
		// The old service may still take a connection while it exits, then drop it: that ends
		// in ErrStopped, and the loop dials again.
		_ = conn.Close()
		if conn, err = redial(ctx, dial); err != nil {
			return nil, nil, nil, err
		}
	}
}

func redial(ctx context.Context, dial func() (*Conn, error)) (*Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, relaunchWait)
	defer cancel()
	tick := time.NewTicker(redialEvery)
	defer tick.Stop()
	for {
		if conn, err := dial(); err == nil {
			return conn, nil
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("o serviço não voltou depois de se atualizar: rode o comando de novo")
		case <-tick.C:
		}
	}
}
