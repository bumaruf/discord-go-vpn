package desktop

import (
	"errors"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// SetUpdateChannel has the service, which updates this PC, keep the channel, and returns once it
// did or why it couldn't.
func (a *App) SetUpdateChannel(channel update.Channel) error {
	return a.choose(control.Request{Op: control.OpUpdateChannel, UpdateChannel: channel},
		&a.updateChannel.Error, func() bool { return a.updateChannel.Channel == channel })
}

// choose has the service save a choice of this PC, and returns once saved holds or refusal, where
// the service's reason goes, is set. Both are read with mu held.
func (a *App) choose(req control.Request, refusal *string, saved func() bool) error {
	a.mu.Lock()
	*refusal = ""
	a.mu.Unlock()
	if err := a.send(req); err != nil {
		return errors.New(errtext.Translate(err))
	}
	ctx, cancel := a.request()
	defer cancel()
	var refused string
	done := false
	a.await(ctx, func() bool {
		refused, done = *refusal, saved()
		return done || refused != "" || a.service == nil
	})
	switch {
	case refused != "":
		return errors.New(refused)
	case !done:
		return errNoService
	}
	return nil
}
