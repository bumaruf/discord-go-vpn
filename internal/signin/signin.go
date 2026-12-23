// Package signin is the way into an account the apps share: the email, the access key when it
// has no account yet, then the code that arrives in it.
package signin

import (
	"context"
	"errors"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/accesskey"
	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
)

var errNotAKey = errors.New("esta chave de acesso tem algum erro de digitação; ela é assim: SHADE-XXXX-XXXX-XXXX")

type Form struct {
	// Server is a server as BaseURL takes it; empty is the default one.
	Server string
	Email  string
	// Key is what the person typed or pasted: an access key, alone or inside the message it
	// came in. Empty until the server asks for one.
	Key    string
	Device string
}

// Login is a login the server knows about. Without KeyRequired, its code is on the way.
type Login struct {
	Email     string
	ExpiresAt string
	// KeyRequired says the email has no account and nothing was sent.
	KeyRequired bool

	client   *apiclient.Client
	response apiclient.LoginResponse
}

// Start asks for a login.
func Start(ctx context.Context, form Form) (*Login, error) {
	server, err := apiclient.BaseURL(form.Server)
	if err != nil {
		return nil, err
	}
	email := strings.TrimSpace(form.Email)
	key, err := readKey(form.Key)
	if err != nil {
		return nil, err
	}
	l := &Login{Email: email, client: &apiclient.Client{Server: server}}
	if err := l.ask(ctx, form.Device, key); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Login) ask(ctx context.Context, device, key string) error {
	response, err := l.client.Login(ctx, apiclient.LoginRequest{
		Email: l.Email, DeviceName: device, AccessKey: key,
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

func readKey(typed string) (string, error) {
	if strings.TrimSpace(typed) == "" {
		return "", nil
	}
	if key, ok := accesskey.Parse(typed); ok {
		return key, nil
	}
	return "", errNotAKey
}

// EnterCode ends the login with the code from the email. Over says the login takes no other.
func (l *Login) EnterCode(ctx context.Context, code string) (session apiclient.Session, over bool, err error) {
	token, account, err := l.client.EnterCode(ctx, l.response, code)
	if err != nil {
		return apiclient.Session{}, apiclient.IsGone(err) || apiclient.IsForbidden(err), err
	}
	return apiclient.Session{Server: l.client.Server, Token: token, Account: account}, false, nil
}
