package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/auth"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
)

const (
	loginsPerEmail   = 5
	loginsPerAddress = 20
	loginWindow      = 15 * time.Minute
)

const (
	accountLookupFailedMessage = "não consegui verificar sua conta agora; tente de novo em instantes"
	suspendedMessage           = "esta conta está suspensa"
	invalidNicknameMessage     = "o apelido precisa ter de 2 a 24 caracteres, com pelo menos uma letra de A a Z ou um número"
)

type loginRequest struct {
	Email      string `json:"email"`
	DeviceName string `json:"device_name"`
	InviteCode string `json:"invite_code,omitempty"`
	Nickname   string `json:"nickname,omitempty"`
}

type loginResponse struct {
	RequestID  string `json:"request_id"`
	PollSecret string `json:"poll_secret"`
	Code       string `json:"code"`
	ExpiresAt  string `json:"expires_at"`
}

type pollRequest struct {
	RequestID  string `json:"request_id"`
	PollSecret string `json:"poll_secret"`
}

// pollResponse has a session only with status "approved".
type pollResponse struct {
	Status       string       `json:"status"`
	SessionToken string       `json:"session_token,omitempty"`
	Account      *accountJSON `json:"account,omitempty"`
}

type accountJSON struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Nickname string `json:"nickname"`
	Role     string `json:"role"`
}

type accountUpdateRequest struct {
	Nickname string `json:"nickname"`
}

type linkRequest struct {
	Token string `json:"token"`
}

type linkResponse struct {
	Email      string `json:"email"`
	DeviceName string `json:"device_name"`
	Code       string `json:"code"`
	Signup     bool   `json:"signup"`
	ExpiresAt  string `json:"expires_at"`
}

const (
	pollPending  = "pending"
	pollApproved = "approved"
)

type identityKey struct{}

func (s *server) accountRoutes(mux *http.ServeMux) {
	enabled := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if s.accounts == nil {
				http.Error(w, "contas não estão habilitadas neste servidor", http.StatusNotFound)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	routes := map[string]http.Handler{
		"POST /v2/auth/login":   http.HandlerFunc(s.handleLogin),
		"POST /v2/auth/poll":    http.HandlerFunc(s.handlePoll),
		"POST /v2/auth/link":    http.HandlerFunc(s.handleLink),
		"POST /v2/auth/confirm": http.HandlerFunc(s.handleConfirm),
		"POST /v2/auth/logout":  s.requireSession(http.HandlerFunc(s.handleLogout)),
		"GET /v2/me":            s.requireSession(http.HandlerFunc(s.handleMe)),
		"PATCH /v2/me":          s.requireSession(http.HandlerFunc(s.handleUpdateAccount)),
		// The invite page reads it, before anyone has a session.
		"GET /v2/signup-links/{code}": http.HandlerFunc(s.handleSignupLink),
	}
	maps.Copy(routes, s.loginQRRoutes())
	maps.Copy(routes, s.accountLeaseRoutes())
	maps.Copy(routes, s.roomRoutes())
	maps.Copy(routes, s.transferRoutes())
	maps.Copy(routes, s.linkRoutes())
	handleGroup(mux, enabled, routes)
}

func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var p loginRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	email, err := account.NormalizeEmail(p.Email)
	if err != nil {
		http.Error(w, "e-mail inválido", http.StatusBadRequest)
		return
	}
	now := s.now()
	if !s.loginsByAddress.take(s.visitorAddr(r), now) || !s.loginsByEmail.take(email, now) {
		http.Error(w, "muitos pedidos de entrada; espere alguns minutos", http.StatusTooManyRequests)
		return
	}

	started, err := s.accounts.StartLogin(r.Context(), account.LoginInput{
		Email:      email,
		DeviceName: cleanLabel(p.DeviceName),
		InviteCode: strings.TrimSpace(p.InviteCode),
		Nickname:   p.Nickname,
	})
	if err != nil {
		status, message := loginFailure(err)
		if status == http.StatusInternalServerError {
			log.Printf("starting a login: %v", err)
		}
		http.Error(w, message, status)
		return
	}
	respond(w, loginResponse{
		RequestID:  started.RequestID,
		PollSecret: started.PollSecret,
		Code:       started.Code,
		ExpiresAt:  started.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func loginFailure(err error) (status int, message string) {
	switch {
	case errors.Is(err, account.ErrInvalidEmail):
		return http.StatusBadRequest, "e-mail inválido"
	case errors.Is(err, account.ErrInvalidNickname):
		return http.StatusBadRequest, invalidNicknameMessage
	case errors.Is(err, account.ErrNoAccount):
		return http.StatusNotFound, "não há conta com este e-mail; para criar uma, abra o link de convite que te mandaram"
	case errors.Is(err, account.ErrSuspended):
		return http.StatusForbidden, suspendedMessage
	case errors.Is(err, account.ErrNotInBeta):
		return http.StatusForbidden, "a v2 ainda está em teste fechado, e este e-mail não foi liberado"
	case errors.Is(err, account.ErrInvalidInvite):
		return http.StatusGone, "este convite não vale mais; peça um novo a quem te convidou"
	default:
		return http.StatusInternalServerError, "não consegui mandar o e-mail de entrada agora; tente de novo em instantes"
	}
}

func (s *server) handlePoll(w http.ResponseWriter, r *http.Request) {
	var p pollRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	res, err := s.accounts.Poll(r.Context(), p.RequestID, p.PollSecret)
	if s.requestFailed(w, err) {
		return
	}
	if res.Token == "" {
		respond(w, pollResponse{Status: pollPending})
		return
	}
	respondSession(w, res)
}

// respondSession answers a new session as an approved poll, which the login QR's redeem shares so
// the apps keep it the same way.
func respondSession(w http.ResponseWriter, res account.PollResult) {
	a := toAccountJSON(res.Account)
	respond(w, pollResponse{Status: pollApproved, SessionToken: res.Token, Account: &a})
}

func (s *server) handleLink(w http.ResponseWriter, r *http.Request) {
	var p linkRequest
	if !decodeRequest(w, r, &p) || !s.allowLinkAttempt(w, r) {
		return
	}
	info, err := s.accounts.Link(r.Context(), p.Token)
	if errors.Is(err, account.ErrRequestGone) {
		s.guesses.loginLinks.fail(s.visitorAddr(r), s.now())
	}
	if s.requestFailed(w, err) {
		return
	}
	respond(w, linkResponse{
		Email:      info.Email,
		DeviceName: info.DeviceName,
		Code:       info.Code,
		Signup:     info.Signup,
		ExpiresAt:  info.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func (s *server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var p linkRequest
	if !decodeRequest(w, r, &p) || !s.allowLinkAttempt(w, r) {
		return
	}
	err := s.accounts.Confirm(r.Context(), p.Token)
	if errors.Is(err, account.ErrRequestGone) {
		s.guesses.loginLinks.fail(s.visitorAddr(r), s.now())
	}
	if s.requestFailed(w, err) {
		return
	}
	respond(w, map[string]bool{"ok": true})
}

// allowLinkAttempt answers 429 to an address that sent too many unknown link tokens.
func (s *server) allowLinkAttempt(w http.ResponseWriter, r *http.Request) bool {
	if s.guesses.loginLinks.blocked(s.visitorAddr(r), s.now()) {
		http.Error(w, "tentativas demais com um link inválido; tente de novo em um minuto", http.StatusTooManyRequests)
		return false
	}
	return true
}

// requestFailed answers a login request's error, if any.
func (s *server) requestFailed(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, account.ErrRequestGone):
		http.Error(w, "este pedido de entrada expirou ou já foi usado; peça outro no app", http.StatusGone)
	case errors.Is(err, account.ErrSuspended):
		http.Error(w, suspendedMessage, http.StatusForbidden)
	default:
		log.Printf("login request: %v", err)
		http.Error(w, accountLookupFailedMessage, http.StatusServiceUnavailable)
	}
	return true
}

func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.accounts.Logout(r.Context(), auth.BearerToken(r)); err != nil {
		log.Printf("logging out: %v", err)
		http.Error(w, accountLookupFailedMessage, http.StatusServiceUnavailable)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (s *server) handleMe(w http.ResponseWriter, r *http.Request) {
	respond(w, toAccountJSON(identityFrom(r.Context()).Account))
}

// handleUpdateAccount changes the nickname on the account last: after a failure halfway the app
// still shows the old one, and saving again finishes the change.
func (s *server) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	var p accountUpdateRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	nickname, ok := account.CleanNickname(p.Nickname)
	if !ok {
		s.nicknameFailed(w, account.ErrInvalidNickname)
		return
	}
	a := identityFrom(r.Context()).Account
	// An app that hangs up doesn't stop it halfway.
	ctx := context.WithoutCancel(r.Context())
	s.nicknames.Lock()
	defer s.nicknames.Unlock()
	if s.rooms != nil {
		if s.nicknameFailed(w, s.rooms.CheckNickname(ctx, a.ID, nickname)) || s.nicknameFailed(w, s.rooms.Rename(ctx, a.ID, nickname)) {
			return
		}
	}
	a, err := s.accounts.SetNickname(ctx, a, nickname)
	if s.nicknameFailed(w, err) {
		return
	}
	s.roomEvents.Notify(rooms.SignalAccount, a.ID)
	respond(w, toAccountJSON(a))
}

func (s *server) nicknameFailed(w http.ResponseWriter, err error) bool {
	var taken *rooms.NameTakenError
	switch {
	case err == nil:
		return false
	case errors.Is(err, account.ErrInvalidNickname):
		http.Error(w, invalidNicknameMessage, http.StatusBadRequest)
	case errors.As(err, &taken):
		http.Error(w, fmt.Sprintf("o endereço %s já é de outra pessoa na sala %s; escolha outro apelido", taken.Name, taken.Room), http.StatusConflict)
	default:
		log.Printf("changing a nickname: %v", err)
		http.Error(w, "não consegui salvar o apelido agora; tente de novo em instantes", http.StatusServiceUnavailable)
	}
	return true
}

// requireSession answers 401 unless the bearer token is a live session, putting its identity
// in the request's context.
func (s *server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addr := s.visitorAddr(r)
		if s.guesses.accountSessions.blocked(addr, s.now()) {
			http.Error(w, "tentativas demais com uma sessão inválida; tente de novo em um minuto", http.StatusTooManyRequests)
			return
		}
		id, ok, err := s.accounts.Authenticate(r.Context(), auth.BearerToken(r))
		if errors.Is(err, account.ErrSuspended) {
			// 401 like any dead session, which every client already signs out on; the text says why.
			http.Error(w, suspendedMessage, http.StatusUnauthorized)
			return
		}
		if err != nil {
			log.Printf("session lookup failed: %v", err)
			http.Error(w, accountLookupFailedMessage, http.StatusServiceUnavailable)
			return
		}
		if !ok {
			s.guesses.accountSessions.fail(addr, s.now())
			http.Error(w, "sessão expirada; entre de novo", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey{}, id)))
	})
}

func identityFrom(ctx context.Context) account.Identity {
	id, _ := ctx.Value(identityKey{}).(account.Identity)
	return id
}

func toAccountJSON(a account.Account) accountJSON {
	return accountJSON{ID: a.ID, Email: a.Email, Nickname: a.Nickname, Role: a.Role}
}

// clientAddr is the address of whoever made the request. Behind the local Caddy, the v2
// routes arrive from loopback with the real address last in X-Forwarded-For, which Caddy
// appends; anywhere else that header is the client's own word and is ignored.
func clientAddr(r *http.Request) string {
	host := hostOf(r.RemoteAddr)
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return host
	}
	forwarded := r.Header.Values("X-Forwarded-For")
	if len(forwarded) == 0 {
		return host
	}
	parts := strings.Split(forwarded[len(forwarded)-1], ",")
	if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
		return last
	}
	return host
}
