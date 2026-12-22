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
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

// The account, which leases Discord's tunnel in place of a connection token.

const requestTimeout = 20 * time.Second

// sessionFile keeps RefreshAccount from writing back a session that ended or was replaced.
var sessionFile sync.Mutex

func saveSession(s apiclient.Session) error {
	sessionFile.Lock()
	defer sessionFile.Unlock()
	return apiclient.SaveSession(s)
}

func forgetSession() {
	sessionFile.Lock()
	defer sessionFile.Unlock()
	apiclient.ForgetSession()
}

func translated(err error) error {
	if err == nil {
		return nil
	}
	if apiclient.IsSignedOut(err) {
		forgetSession()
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

// RefreshAccount saves the account as the server has it now, such as a nickname changed on the
// PC. It blocks on the network, and does nothing when the server doesn't answer.
func RefreshAccount() {
	sess, ok := apiclient.LoadSession()
	if !ok {
		return
	}
	ctx, cancel := request()
	defer cancel()
	account, err := sess.Client().Me(ctx)
	if err != nil {
		return
	}
	sessionFile.Lock()
	defer sessionFile.Unlock()
	// The person may have signed out, or into another account, meanwhile.
	if now, ok := apiclient.LoadSession(); ok && now.Token == sess.Token {
		now.Account = account
		_ = apiclient.SaveSession(now)
	}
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
	return translated(saveSession(apiclient.Session{Server: l.client.Server, Token: token, Account: account}))
}

func (l *Login) Cancel() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.cancel != nil {
		l.cancel()
	}
}

// LoginLink is what a login QR the PC shows carries; Host is the server as a person reads it.
type LoginLink struct {
	Server string
	Code   string
	Host   string
}

// ParseLoginLink reads a login QR the app's own reader read.
func ParseLoginLink(raw string) (*LoginLink, error) {
	server, code, ok := apiclient.ParseLoginLink(raw)
	if !ok {
		return nil, errors.New("este QR não é um QR de entrada do Shade")
	}
	return &LoginLink{Server: server, Code: code, Host: apiclient.Host(server)}, nil
}

// ParseOpenedLoginLink reads a shade://login link another app (a web page, the camera) opened
// the app with. Nothing vouches for where it came from, so its server must use HTTPS.
func ParseOpenedLoginLink(raw string) (*LoginLink, error) {
	link, err := ParseLoginLink(raw)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(link.Server, "https://") {
		return nil, errors.New("este link de entrada não usa HTTPS; para entrar nesse servidor, leia o QR pelo botão Ler QR do PC")
	}
	return link, nil
}

// RedeemLoginQR logs this phone into the account of a login QR and saves the session, which is
// independent of the PC's.
func RedeemLoginQR(server, code, device string) error {
	client := &apiclient.Client{Server: server}
	ctx, cancel := request()
	defer cancel()
	token, account, err := client.RedeemLoginQR(ctx, code, device)
	if err != nil {
		return translated(err)
	}
	return translated(saveSession(apiclient.Session{Server: server, Token: token, Account: account}))
}

// Logout ends the session here and, when it answers, on the server.
func Logout() {
	if sess, ok := apiclient.LoadSession(); ok {
		ctx, cancel := request()
		_ = sess.Client().Logout(ctx)
		cancel()
	}
	forgetSession()
}

// ConnectAccount runs Discord's tunnel with the signed-in account instead of a
// connection token. A session the server refused is forgotten.
func ConnectAccount(label string, host Host) (*Session, error) {
	sess, ok := apiclient.LoadSession()
	if !ok {
		return nil, errors.New("entre na sua conta primeiro")
	}
	prov := profile.Provisioning{Server: sess.Server, Session: sess.Token, Label: label}
	source, err := profile.Open("", prov)
	if why := profile.SessionRefusal(err); why != nil {
		forgetSession()
		return nil, why
	}
	// Any other failure leaves the supervisor retrying, as with a token.
	s := &Session{label: label, server: hostOf(sess.Server)}
	s.start(supervisor.Options{Provision: prov, Source: source}, host, profile.LeaseOrigin)
	return s, nil
}

func hostOf(server string) string {
	return strings.TrimPrefix(strings.TrimPrefix(server, "https://"), "http://")
}
