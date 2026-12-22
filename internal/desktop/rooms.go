package desktop

import (
	"context"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
)

const (
	activityLimit = 30
	feedRetry     = 5 * time.Second
)

func (a *App) Rooms() ([]apiclient.Room, error) {
	a.mu.Lock()
	choices := a.roomChoices
	a.mu.Unlock()
	list, err := call(a, func(ctx context.Context, c *apiclient.Client) ([]apiclient.Room, error) { return c.Rooms(ctx) })
	if err == nil {
		a.forgetLeftRooms(list, choices)
	}
	return list, err
}

func (a *App) CreateRoom(name string, maxMembers int) (apiclient.Room, error) {
	return change(a, func(ctx context.Context, c *apiclient.Client) (apiclient.Room, error) {
		return c.CreateRoom(ctx, apiclient.CreateRoom{Name: name, MaxMembers: maxMembers})
	})
}

func (a *App) PreviewRoom(code string) (apiclient.RoomPreview, error) {
	return call(a, func(ctx context.Context, c *apiclient.Client) (apiclient.RoomPreview, error) {
		return c.PreviewRoom(ctx, code)
	})
}

func (a *App) JoinRoom(code string) (apiclient.Room, error) {
	return change(a, func(ctx context.Context, c *apiclient.Client) (apiclient.Room, error) {
		room, err := c.JoinRoom(ctx, code)
		if err == nil {
			a.startRoomOn(room.ID)
		}
		return room, err
	})
}

func (a *App) UpdateRoom(id, name string, maxMembers int) (apiclient.Room, error) {
	return change(a, func(ctx context.Context, c *apiclient.Client) (apiclient.Room, error) {
		return c.UpdateRoom(ctx, id, apiclient.CreateRoom{Name: name, MaxMembers: maxMembers})
	})
}

func (a *App) KickMember(id, accountID string) (apiclient.Room, error) {
	return change(a, func(ctx context.Context, c *apiclient.Client) (apiclient.Room, error) {
		return c.KickMember(ctx, id, accountID)
	})
}

func (a *App) TransferRoom(id, accountID string) (apiclient.Room, error) {
	return change(a, func(ctx context.Context, c *apiclient.Client) (apiclient.Room, error) {
		return c.TransferRoom(ctx, id, accountID)
	})
}

func (a *App) RotateCode(id string) (apiclient.Room, error) {
	return change(a, func(ctx context.Context, c *apiclient.Client) (apiclient.Room, error) { return c.RotateCode(ctx, id) })
}

func (a *App) LeaveRoom(id string) error {
	_, err := change(a, func(ctx context.Context, c *apiclient.Client) (struct{}, error) {
		return struct{}{}, c.LeaveRoom(ctx, id)
	})
	return err
}

func (a *App) DeleteRoom(id string) error {
	_, err := change(a, func(ctx context.Context, c *apiclient.Client) (struct{}, error) {
		return struct{}{}, c.DeleteRoom(ctx, id)
	})
	return err
}

func (a *App) Activity() ([]apiclient.Event, error) {
	return call(a, func(ctx context.Context, c *apiclient.Client) ([]apiclient.Event, error) {
		return c.Activity(ctx, activityLimit)
	})
}

// change runs a change and tells the room interface at once, rather than
// when the server's event arrives.
func change[T any](a *App, f func(ctx context.Context, c *apiclient.Client) (T, error)) (T, error) {
	out, err := call(a, f)
	if err == nil {
		a.refreshNetwork()
		a.emit.Emit(EventRooms, nil)
	}
	return out, err
}

// startFeed follows the account's events, so changes made elsewhere, by
// other members or on another PC, show up without reloading.
func (a *App) startFeed() {
	ctx, cancel := context.WithCancel(a.ctx)
	a.mu.Lock()
	if a.cancelFeed != nil {
		a.cancelFeed()
	}
	a.cancelFeed = cancel
	a.mu.Unlock()
	go func() {
		for ctx.Err() == nil {
			a.setFeedOpened(false)
			err := a.client().Events(ctx, func(name string, _ []byte) {
				switch name {
				case apiclient.EventOpen:
					a.setFeedOpened(true)
					a.retryUnavailable()
				case apiclient.EventRooms, apiclient.EventPeers:
					a.emit.Emit(EventRooms, nil)
				}
			})
			if apiclient.IsSignedOut(err) {
				a.signedOut()
				return
			}
			select {
			case <-ctx.Done():
			case <-time.After(feedRetry):
			}
		}
	}()
}

func (a *App) stopFeed() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelFeed != nil {
		a.cancelFeed()
		a.cancelFeed = nil
	}
	a.feedOpened = false
}

func (a *App) setFeedOpened(opened bool) {
	a.mu.Lock()
	a.feedOpened = opened
	a.mu.Unlock()
}
