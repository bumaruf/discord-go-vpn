package desktop

import (
	"context"
	"errors"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/roomname"
	"github.com/bumaruf/discord-go-vpn/internal/signin"
)

// LoginForm is the sign-in screen. AccessKey stays empty until the server asks for one.
type LoginForm struct {
	Server    string `json:"server"`
	Email     string `json:"email"`
	AccessKey string `json:"access_key"`
}

// LoginStarted is a login whose code is on the way, or the access key it needs first.
type LoginStarted struct {
	Email       string `json:"email"`
	ExpiresAt   string `json:"expires_at"`
	KeyRequired bool   `json:"key_required"`
	// KeyProblem is why the v1 token left on this PC didn't stand for the key, if there is one.
	KeyProblem string `json:"key_problem,omitempty"`
}

// CodeRefusal is why a code didn't sign in, or empty. Over says the login takes no other code.
type CodeRefusal struct {
	Error string `json:"error"`
	Over  bool   `json:"over"`
}

var errNoLogin = errors.New("este pedido de entrada acabou; peça outro código")

// StartLogin sends the code to the email, or asks for the access key of one without account,
// which a v1 token left on this PC stands for. A new start replaces the previous one.
func (a *App) StartLogin(form LoginForm) (LoginStarted, error) {
	a.mu.Lock()
	a.loginAsks++
	ask := a.loginAsks
	a.mu.Unlock()
	ctx, cancel := a.request()
	defer cancel()
	login, err := signin.Start(ctx, signin.Form{
		Server: form.Server, Email: form.Email, Key: form.AccessKey, Device: apiclient.DeviceName(),
	}, a.savedPass())
	if err != nil {
		return LoginStarted{}, errors.New(errtext.Translate(err))
	}
	a.mu.Lock()
	if ask == a.loginAsks {
		a.login, a.loginEnds = login, time.Time{}
		if ends, err := time.Parse(time.RFC3339, login.ExpiresAt); err == nil && !login.KeyRequired {
			a.loginEnds = ends
		}
	}
	a.mu.Unlock()
	return LoginStarted{
		Email: login.Email, ExpiresAt: login.ExpiresAt, KeyRequired: login.KeyRequired,
		KeyProblem: errtext.Translate(login.KeyProblem),
	}, nil
}

// savedPass is the Pass of the v1 token in the person's folder and, without one or when that is
// refused, of the service's; nil without either.
func (a *App) savedPass() signin.Pass {
	a.mu.Lock()
	here, service := a.tokenInUserConfig, a.tokenInService
	a.mu.Unlock()
	var pass signin.Pass
	if here {
		pass = signin.SavedPass()
	}
	switch {
	case !service:
		return pass
	case pass == nil:
		return a.servicePass
	}
	return func(ctx context.Context, email string) (string, error) {
		if key, err := pass(ctx, email); err == nil {
			return key, nil
		}
		return a.servicePass(ctx, email)
	}
}

func (a *App) servicePass(ctx context.Context, email string) (string, error) {
	a.mu.Lock()
	a.invitePass = nil
	a.mu.Unlock()
	if err := a.send(control.Request{Op: control.OpInvitePass, Email: email}); err != nil {
		return "", err
	}
	var answer *control.InvitePass
	a.await(ctx, func() bool {
		if a.invitePass != nil && a.invitePass.Email == email {
			answer = a.invitePass
		}
		return answer != nil || a.service == nil
	})
	if answer == nil {
		return "", errNoService
	}
	if answer.Error != "" {
		return "", errors.New(answer.Error)
	}
	return answer.Key, nil
}

// EnterCode signs in with the code from the email.
func (a *App) EnterCode(code string) CodeRefusal {
	a.mu.Lock()
	login := a.login
	a.mu.Unlock()
	if login == nil {
		return CodeRefusal{Error: errNoLogin.Error(), Over: true}
	}
	ctx, cancel := a.request()
	defer cancel()
	sess, over, err := login.EnterCode(ctx, code)
	if err != nil {
		return CodeRefusal{Error: errtext.Translate(err), Over: over}
	}
	a.mu.Lock()
	current := a.login == login
	if current {
		a.login = nil
	}
	a.mu.Unlock()
	if !current {
		// Went back or asked for another meanwhile: this session is nobody's.
		_ = sess.Client().Logout(ctx)
		return CodeRefusal{Error: errNoLogin.Error(), Over: true}
	}
	if err := apiclient.SaveSession(sess); err != nil {
		_ = sess.Client().Logout(ctx)
		return CodeRefusal{Error: "não consegui salvar a sessão: " + errtext.Translate(err), Over: true}
	}
	a.signIn(sess)
	a.publish()
	a.startFeed()
	_ = a.NetworkUp()
	a.replaceTunnel()
	return CodeRefusal{}
}

func (a *App) CancelLogin() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loginAsks++
	a.login = nil
}

// Logout ends the share link, takes down the rooms and the Discord tunnel, which lease with the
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
	a.dropShareLink()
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
	a.dropShareLink()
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
