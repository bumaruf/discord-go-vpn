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
	a.mu.Lock()
	a.updateChannel.Error = ""
	a.mu.Unlock()
	if err := a.send(control.Request{Op: control.OpUpdateChannel, UpdateChannel: channel}); err != nil {
		return errors.New(errtext.Translate(err))
	}
	ctx, cancel := a.request()
	defer cancel()
	var refused string
	saved := false
	a.await(ctx, func() bool {
		refused, saved = a.updateChannel.Error, a.updateChannel.Channel == channel
		return saved || refused != "" || a.service == nil
	})
	switch {
	case refused != "":
		return errors.New(refused)
	case !saved:
		return errNoService
	}
	return nil
}
