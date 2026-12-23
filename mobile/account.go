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
	"github.com/bumaruf/discord-go-vpn/internal/signin"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
)

// The account, which leases Discord's tunnel in place of a connection token.

const requestTimeout = 20 * time.Second

// sessionFile keeps RefreshAccount from writing back a session that ended or was replaced.
var sessionFile sync.Mutex

func saveSession(s apiclient.Session) error {
	sessionFile.Lock()
	defer sessionFile.Unlock()
	if err := apiclient.SaveSession(s); err != nil {
		return err
	}
	clearRefusal()
	reportAsAccount()
	return nil
}

func forgetSession() {
	sessionFile.Lock()
	defer sessionFile.Unlock()
	apiclient.ForgetSession()
	reportAsAccount()
}

// forgetRefusedSession forgets the session the server refused, unless another replaced it.
func forgetRefusedSession(token, why string) {
	sessionFile.Lock()
	defer sessionFile.Unlock()
	if now, ok := apiclient.LoadSession(); ok && now.Token == token {
		apiclient.ForgetSession()
		reportAsAccount()
		saveRefusal(why)
	}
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

// Login is a login waiting for the code from the email, or for the access key when KeyRequired.
type Login struct {
	Email       string
	KeyRequired bool
	// KeyProblem is why the connection token saved here didn't stand for the key, if there is one.
	KeyProblem string

	login *signin.Login
}

// CodeRefusal is why a code didn't sign in. Over says the login takes no other.
type CodeRefusal struct {
	Reason string
	Over   bool
}

// StartLogin sends the code to the email. One without account needs a key: an access key or a
// connection token, which the one saved here stands for.
func StartLogin(server, email, key, device string) (*Login, error) {
	ctx, cancel := request()
	defer cancel()
	l, err := signin.Start(ctx, signin.Form{Server: server, Email: email, Key: key, Device: device}, signin.SavedPass())
	if err != nil {
		return nil, translated(err)
	}
	return &Login{Email: l.Email, KeyRequired: l.KeyRequired, KeyProblem: errtext.Translate(l.KeyProblem), login: l}, nil
}

// EnterCode saves the session of a right code and returns nil.
func (l *Login) EnterCode(code string) *CodeRefusal {
	ctx, cancel := request()
	defer cancel()
	sess, over, err := l.login.EnterCode(ctx, code)
	if err != nil {
		return &CodeRefusal{Reason: errtext.Translate(err), Over: over}
	}
	if err := saveSession(sess); err != nil {
		_ = sess.Client().Logout(ctx)
		return &CodeRefusal{Reason: "não consegui salvar a sessão: " + errtext.Translate(err), Over: true}
	}
	return nil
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

// connectAccount runs Discord's tunnel with the signed-in account instead of a
// connection token. A session the server refused is forgotten.
func connectAccount(label string, host Host) (*Session, error) {
	sess, ok := apiclient.LoadSession()
	if !ok {
		return nil, errNoAccess
	}
	prov := profile.Provisioning{Server: sess.Server, Session: sess.Token, Label: label}
	source, err := profile.Open("", prov)
	if why := profile.SessionRefusal(err); why != nil {
		forgetRefusedSession(sess.Token, why.Error())
		return nil, why
	}
	// Any other failure leaves the supervisor retrying, as with a token.
	s := &Session{label: label, server: hostOf(sess.Server), account: sess.Token}
	s.start(supervisor.Options{Provision: prov, Source: source}, host, profile.LeaseOrigin)
	return s, nil
}

func hostOf(server string) string {
	return strings.TrimPrefix(strings.TrimPrefix(server, "https://"), "http://")
}
