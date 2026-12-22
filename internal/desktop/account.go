package desktop

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/roomname"
)

// LoginForm is the login screen, or the signup one when InviteCode is set.
type LoginForm struct {
	Server     string `json:"server"`
	Email      string `json:"email"`
	InviteCode string `json:"invite_code"`
}

// LoginStarted is what the waiting screen shows.
type LoginStarted struct {
	Email     string `json:"email"`
	Code      string `json:"code"`
	ExpiresAt string `json:"expires_at"`
}

// LoginResult ends a login, successful when Error is empty.
type LoginResult struct {
	Error string `json:"error,omitempty"`
}

// StartLogin sends the email and waits for its button in the background,
// reporting with EventLogin. A new start cancels the previous one.
func (a *App) StartLogin(form LoginForm) (LoginStarted, error) {
	server, err := apiclient.BaseURL(form.Server)
	if err != nil {
		return LoginStarted{}, err
	}
	client := &apiclient.Client{Server: server}
	ctx, cancel := a.request()
	login, err := client.Login(ctx, apiclient.LoginRequest{
		Email: strings.TrimSpace(form.Email), DeviceName: apiclient.DeviceName(),
		InviteCode: strings.TrimSpace(form.InviteCode),
	})
	cancel()
	if err != nil {
		return LoginStarted{}, errors.New(errtext.Translate(err))
	}

	waitCtx, stop := context.WithCancel(a.ctx)
	a.mu.Lock()
	if a.cancelLogin != nil {
		a.cancelLogin()
	}
	a.cancelLogin = stop
	a.mu.Unlock()

	go func() {
		defer stop()
		token, account, err := client.WaitApproval(waitCtx, login)
		if waitCtx.Err() != nil {
			return
		}
		if err != nil {
			a.emit.Emit(EventLogin, LoginResult{Error: errtext.Translate(err)})
			return
		}
		sess := apiclient.Session{Server: server, Token: token, Account: account}
		if err := apiclient.SaveSession(sess); err != nil {
			a.emit.Emit(EventLogin, LoginResult{Error: "não consegui salvar a sessão: " + errtext.Translate(err)})
			return
		}
		a.signIn(sess)
		a.emit.Emit(EventLogin, LoginResult{})
		a.publish()
		a.startFeed()
		_ = a.NetworkUp()
		a.replaceTunnel()
	}()
	return LoginStarted{Email: form.Email, Code: login.Code, ExpiresAt: login.ExpiresAt}, nil
}

func (a *App) CancelLogin() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelLogin != nil {
		a.cancelLogin()
		a.cancelLogin = nil
	}
}

// Logout ends the transfers, takes down the rooms and the Discord tunnel, which lease with the
// session, then ends the session on the server and here. The server releases a lease only with
// the session, so it is revoked once the service reports both down, or when that takes too long.
func (a *App) Logout() error {
	// lending waits for a click already on its way to the service, which then comes down too.
	a.lending.Lock()
	a.mu.Lock()
	already := a.signingOut
	a.signingOut = true
	a.mu.Unlock()
	a.lending.Unlock()
	if already {
		return nil
	}
	a.publish()
	quitCtx, cancelQuit := a.request()
	a.quitTransfers(quitCtx)
	cancelQuit()
	// Its events could bring the rooms back up meanwhile.
	a.stopFeed()
	_ = a.networkDown()
	a.mu.Lock()
	tunnelUp := !a.discord.idle() || a.connectSent
	a.mu.Unlock()
	if tunnelUp {
		// Not DiscordDisconnect, which would be remembered as the person's choice.
		_ = a.disconnectDiscord()
	}
	waitCtx, cancel := a.request()
	a.await(waitCtx, func() bool { return a.discord.idle() && !a.connectSent && a.network.down() })
	cancel()

	ctx, cancel := a.request()
	defer cancel()
	// A server that doesn't answer still loses the session here.
	_ = a.client().Logout(ctx)
	a.signedOut()
	return nil
}

func (a *App) signedOut() {
	a.mu.Lock()
	// Under mu, so that keepAccount never writes it back.
	apiclient.ForgetSession()
	a.session, a.loggedIn, a.signingOut = apiclient.Session{}, false, false
	a.mu.Unlock()
	a.stopFeed()
	a.forgetTransfers()
	a.publish()
}

// UpdateNickname changes the account's nickname, here, in its rooms and on its other devices.
func (a *App) UpdateNickname(nickname string) error {
	a.askingAccount.Lock()
	defer a.askingAccount.Unlock()
	_, err := change(a, func(ctx context.Context, c *apiclient.Client) (apiclient.Account, error) {
		account, err := c.UpdateAccount(ctx, apiclient.AccountUpdate{Nickname: nickname})
		if err == nil {
			a.keepAccount(c.Session, account)
		}
		return account, err
	})
	return err
}

// RoomName is what a nickname answers to in its rooms' DNS, or empty when it gives no name.
func (a *App) RoomName(nickname string) string { return roomname.Of(nickname) }

// refreshAccount takes the changes made to the account on another device.
func (a *App) refreshAccount() {
	a.askingAccount.Lock()
	defer a.askingAccount.Unlock()
	ctx, cancel := a.request()
	defer cancel()
	c := a.client()
	// The next time the events open tries again.
	if account, err := c.Me(ctx); err == nil {
		a.keepAccount(c.Session, account)
	}
}

// checkAccount refreshes an account saved without a nickname, and gives up waiting for a server
// that takes long: the person chooses one, or goes on.
func (a *App) checkAccount() {
	refreshed := make(chan struct{})
	go func() {
		a.refreshAccount()
		close(refreshed)
	}()
	select {
	case <-refreshed:
	case <-time.After(accountCheckLimit):
	}
	a.mu.Lock()
	a.accountChecked = true
	a.mu.Unlock()
	a.publish()
}

// keepAccount saves what the server says of the account, unless the session it was asked with
// ended meanwhile.
func (a *App) keepAccount(token string, account apiclient.Account) {
	a.mu.Lock()
	current := a.session.Account
	changed := a.loggedIn && a.session.Token == token && account.ID == current.ID && account != current
	if changed {
		a.session.Account = account
		_ = apiclient.SaveSession(a.session)
	}
	a.mu.Unlock()
	if changed {
		a.publish()
	}
}

// CreateLoginQR asks for a login QR, which the phone reads to sign into this account.
func (a *App) CreateLoginQR() (apiclient.LoginQR, error) {
	return call(a, func(ctx context.Context, c *apiclient.Client) (apiclient.LoginQR, error) { return c.CreateLoginQR(ctx) })
}

// SignupLink shows who invited, before signing up.
func (a *App) SignupLink(server, code string) (apiclient.SignupLink, error) {
	base, err := apiclient.BaseURL(server)
	if err != nil {
		return apiclient.SignupLink{}, err
	}
	ctx, cancel := a.request()
	defer cancel()
	link, err := (&apiclient.Client{Server: base}).SignupLink(ctx, code)
	if err != nil {
		return link, errors.New(errtext.Translate(err))
	}
	return link, nil
}
