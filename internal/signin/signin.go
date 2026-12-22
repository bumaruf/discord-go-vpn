// Package signin is the way into an account the apps share: the email, the access key when it
// has no account yet, then the code that arrives in it.
package signin

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/accesskey"
	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
)

var errNotAKey = errors.New("esta chave de acesso tem algum erro de digitação; ela é assim: SHADE-XXXX-XXXX-XXXX")

type Form struct {
	// Server is a server as BaseURL takes it; empty is the default one.
	Server string
	Email  string
	// Key is what the person typed or pasted: an access key or a v1 connection token, alone or
	// inside the message it came in. Empty until the server asks for one.
	Key    string
	Device string
}

// Login is a login the server knows about. Without KeyRequired, its code is on the way.
type Login struct {
	Email     string
	ExpiresAt string
	// KeyRequired says the email has no account and nothing was sent.
	KeyRequired bool
	// KeyProblem is why the v1 token left on this device couldn't stand for the key, if there is one.
	KeyProblem error

	client   *apiclient.Client
	response apiclient.LoginResponse
}

// Pass trades a v1 invite for a key that signs email up.
type Pass func(ctx context.Context, email string) (key string, err error)

// Start asks for a login. savedPass, when not nil, stands for the key of an email without
// account, so someone coming from v1 types none.
func Start(ctx context.Context, form Form, savedPass Pass) (*Login, error) {
	server, err := apiclient.BaseURL(form.Server)
	if err != nil {
		return nil, err
	}
	email := strings.TrimSpace(form.Email)
	key, err := readKey(ctx, form.Key, email)
	if err != nil {
		return nil, err
	}
	l := &Login{Email: email, client: &apiclient.Client{Server: server}}
	if err := l.ask(ctx, form.Device, key); err != nil {
		return nil, err
	}
	if !l.KeyRequired || savedPass == nil {
		return l, nil
	}
	if key, err = savedPass(ctx, email); err == nil {
		err = l.ask(ctx, form.Device, key)
	}
	l.KeyProblem = err
	return l, nil
}

func (l *Login) ask(ctx context.Context, device, key string) error {
	response, err := l.client.Login(ctx, apiclient.LoginRequest{
		Email: l.Email, DeviceName: device, AccessKey: key, TypedCode: true,
	})
	if err != nil {
		return err
	}
	if !response.AccessKeyRequired && response.RequestID == "" {
		return errors.New("o servidor não respondeu ao pedido de entrada")
	}
	l.response, l.ExpiresAt, l.KeyRequired = response, response.ExpiresAt, response.AccessKeyRequired
	return nil
}

var tokenInText = regexp.MustCompile(`dgv1_[A-Za-z0-9_-]+`)

// readKey is the key to send for what was typed: a v1 token never goes to the server typed in
// the form, only to its own.
func readKey(ctx context.Context, typed, email string) (string, error) {
	if strings.TrimSpace(typed) == "" {
		return "", nil
	}
	if key, ok := accesskey.Parse(typed); ok {
		return key, nil
	}
	for _, text := range []string{typed, tokenInText.FindString(typed)} {
		if token, err := connectiontoken.Parse(text); err == nil {
			return PassFor(token)(ctx, email)
		}
	}
	return "", errNotAKey
}

// SavedPass is the Pass of the v1 token saved in this process's config folder, or nil.
func SavedPass() Pass {
	token, err := connectiontoken.Parse(connectiontoken.Saved())
	if err != nil {
		return nil
	}
	return PassFor(token)
}

// PassFor asks the server the token names, whose certificate it pins.
func PassFor(token connectiontoken.Token) Pass {
	return func(ctx context.Context, email string) (string, error) {
		pinned, err := profile.PinnedClient(token.Fingerprint)
		if err != nil {
			return "", err
		}
		return (&apiclient.Client{Server: token.Server, HTTP: pinned}).InvitePass(ctx, token.Invite, email)
	}
}

// EnterCode ends the login with the code from the email. Over says the login takes no other.
func (l *Login) EnterCode(ctx context.Context, code string) (session apiclient.Session, over bool, err error) {
	token, account, err := l.client.EnterCode(ctx, l.response, code)
	if err != nil {
		return apiclient.Session{}, apiclient.IsGone(err) || apiclient.IsForbidden(err), err
	}
	return apiclient.Session{Server: l.client.Server, Token: token, Account: account}, false, nil
}
