//go:build linux

package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/desktop"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
)

// Account, rooms and the room network, the same as the desktop app's. Lists
// and rooms cross as JSON in the /v2 shapes (testdata/contracts), which the
// app reads with org.json.

const requestTimeout = 20 * time.Second

func translated(err error) error {
	if err == nil {
		return nil
	}
	if apiclient.IsSignedOut(err) {
		apiclient.ForgetSession()
	}
	return errors.New(errtext.Translate(err))
}

func request() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), requestTimeout)
}

func DefaultServer() string { return apiclient.DefaultServer }

// AccountJSON is the signed-in account ({"id","email","nickname","role"}), or
// empty when no one is signed in.
func AccountJSON() string {
	sess, ok := apiclient.LoadSession()
	if !ok {
		return ""
	}
	out, _ := json.Marshal(sess.Account)
	return string(out)
}

// Login is a login waiting for the email's button.
type Login struct {
	Email     string
	Code      string
	ExpiresAt string

	client *apiclient.Client
	resp   apiclient.LoginResponse

	mu     sync.Mutex
	cancel context.CancelFunc
}

// StartLogin sends the login email; inviteCode and nickname sign up.
func StartLogin(server, email, inviteCode, nickname, device string) (*Login, error) {
	base, err := apiclient.BaseURL(server)
	if err != nil {
		return nil, err
	}
	client := &apiclient.Client{Server: base}
	ctx, cancel := request()
	defer cancel()
	resp, err := client.Login(ctx, apiclient.LoginRequest{
		Email: strings.TrimSpace(email), DeviceName: device,
		InviteCode: strings.TrimSpace(inviteCode), Nickname: strings.TrimSpace(nickname),
	})
	if err != nil {
		return nil, translated(err)
	}
	return &Login{Email: strings.TrimSpace(email), Code: resp.Code, ExpiresAt: resp.ExpiresAt, client: client, resp: resp}, nil
}

// Await blocks until the email's button is pressed and saves the session; the
// app calls it off the main thread. Not Wait: Java's Object.wait is final.
func (l *Login) Await() error {
	ctx, cancel := context.WithCancel(context.Background())
	l.mu.Lock()
	l.cancel = cancel
	l.mu.Unlock()
	defer cancel()
	token, account, err := l.client.WaitApproval(ctx, l.resp)
	if err != nil {
		return translated(err)
	}
	return translated(apiclient.SaveSession(apiclient.Session{Server: l.client.Server, Token: token, Account: account}))
}

func (l *Login) Cancel() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cancel != nil {
		l.cancel()
	}
}

// Logout ends the session here and, when it answers, on the server.
func Logout() {
	if sess, ok := apiclient.LoadSession(); ok {
		ctx, cancel := request()
		_ = sess.Client().Logout(ctx)
		cancel()
	}
	apiclient.ForgetSession()
}

// ParseLink reads an invite or room link as {"kind","code","server"}, or
// returns empty for anything else.
func ParseLink(raw string) string {
	link, ok := desktop.ParseLink(raw)
	if !ok {
		return ""
	}
	out, _ := json.Marshal(link)
	return string(out)
}

func call(f func(ctx context.Context, c *apiclient.Client) (any, error)) (string, error) {
	sess, ok := apiclient.LoadSession()
	if !ok {
		return "", errors.New("entre na sua conta primeiro")
	}
	ctx, cancel := request()
	defer cancel()
	v, err := f(ctx, sess.Client())
	if err != nil {
		return "", translated(err)
	}
	out, err := json.Marshal(v)
	return string(out), err
}

func RoomsJSON() (string, error) {
	return call(func(ctx context.Context, c *apiclient.Client) (any, error) {
		list, err := c.Rooms(ctx)
		if list == nil {
			list = []apiclient.Room{}
		}
		return list, err
	})
}

func CreateRoom(name string, maxMembers int) (string, error) {
	return call(func(ctx context.Context, c *apiclient.Client) (any, error) {
		return c.CreateRoom(ctx, apiclient.CreateRoom{Name: strings.TrimSpace(name), MaxMembers: maxMembers})
	})
}

func PreviewRoom(code string) (string, error) {
	return call(func(ctx context.Context, c *apiclient.Client) (any, error) { return c.PreviewRoom(ctx, code) })
}

func JoinRoom(code string) (string, error) {
	return call(func(ctx context.Context, c *apiclient.Client) (any, error) { return c.JoinRoom(ctx, code) })
}

func LeaveRoom(id string) error {
	_, err := call(func(ctx context.Context, c *apiclient.Client) (any, error) { return nil, c.LeaveRoom(ctx, id) })
	return err
}

func DeleteRoom(id string) error {
	_, err := call(func(ctx context.Context, c *apiclient.Client) (any, error) { return nil, c.DeleteRoom(ctx, id) })
	return err
}

// RoomLink is the page a room's code is shared as, or empty when the server
// isn't the default one, whose pages are known.
func RoomLink(code string) string {
	sess, ok := apiclient.LoadSession()
	pages := apiclient.PagesFor(sess.Server)
	if !ok || pages == "" {
		return ""
	}
	return pages + "/s/" + code
}
