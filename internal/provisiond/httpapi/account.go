package httpapi

import (
	"context"
	"errors"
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

	// Wrong typed codes, beyond the account.CodeAttempts of a request. The email's count stops
	// someone who guesses from many addresses; its window is short because anyone who knows the
	// email can fill it, and keep its person from signing in anew.
	wrongCodesPerAddress = 20
	wrongCodesPerEmail   = 20
	wrongCodesWindow     = time.Hour
)

const (
	accountLookupFailedMessage = "não consegui verificar sua conta agora; tente de novo em instantes"
	invalidAccessKeyMessage    = "esta chave de acesso não vale: confira, ou peça outra a quem te convidou"
	suspendedMessage           = "esta conta está suspensa"
	invalidNicknameMessage     = "o apelido precisa ter de 2 a 24 caracteres, com pelo menos uma letra de A a Z ou um número"
)

type loginRequest struct {
	Email      string `json:"email"`
	DeviceName string `json:"device_name"`
	AccessKey  string `json:"access_key,omitempty"`
	Nickname   string `json:"nickname,omitempty"`
}

// loginResponse has only AccessKeyRequired when the email has no account and came without key.
type loginResponse struct {
	RequestID         string `json:"request_id,omitempty"`
	PollSecret        string `json:"poll_secret,omitempty"`
	ExpiresAt         string `json:"expires_at,omitempty"`
	AccessKeyRequired bool   `json:"access_key_required,omitempty"`
}

type codeRequest struct {
	RequestID  string `json:"request_id"`
	PollSecret string `json:"poll_secret"`
	Code       string `json:"code"`
}

// sessionResponse is a new session. Its status is always sessionApproved.
type sessionResponse struct {
	Status       string      `json:"status"`
	SessionToken string      `json:"session_token"`
	Account      accountJSON `json:"account"`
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

const sessionApproved = "approved"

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
		"POST /v2/auth/login":  http.HandlerFunc(s.handleLogin),
		"POST /v2/auth/code":   http.HandlerFunc(s.handleCode),
		"POST /v2/auth/logout": s.requireSession(http.HandlerFunc(s.handleLogout)),
		"GET /v2/me":           s.requireSession(http.HandlerFunc(s.handleMe)),
		"PATCH /v2/me":         s.requireSession(http.HandlerFunc(s.handleUpdateAccount)),
	}
	maps.Copy(routes, s.loginQRRoutes())
	maps.Copy(routes, s.accountLeaseRoutes())
	maps.Copy(routes, s.roomRoutes())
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
	if !s.loginsByAddress.take(s.visitorNetwork(r), now) || !s.loginsByEmail.take(email, now) {
		http.Error(w, "muitos pedidos de entrada; espere alguns minutos", http.StatusTooManyRequests)
		return
	}
	if s.wrongCodesByEmail.blocked(email, now) {
		http.Error(w, "códigos errados demais para este e-mail; tente de novo em uma hora", http.StatusTooManyRequests)
		return
	}

	started, err := s.accounts.StartLogin(r.Context(), account.LoginInput{
		Email:      email,
		DeviceName: cleanLabel(p.DeviceName),
		AccessKey:  strings.TrimSpace(p.AccessKey),
		Nickname:   p.Nickname,
	})
	if err != nil {
		if errors.Is(err, account.ErrNoAccount) {
			s.loginsByEmail.giveBack(email, now)
			respond(w, loginResponse{AccessKeyRequired: true})
			return
		}
		status, message := loginFailure(err)
		if status == http.StatusInternalServerError {
			// The email may have left before the failure.
			log.Printf("starting a login: %v", err)
		} else {
			// The email's limit is about its inbox, and a refusal sends nothing.
			s.loginsByEmail.giveBack(email, now)
		}
		http.Error(w, message, status)
		return
	}
	respond(w, loginResponse{
		RequestID:  started.RequestID,
		PollSecret: started.PollSecret,
		ExpiresAt:  started.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

func loginFailure(err error) (status int, message string) {
	switch {
	case errors.Is(err, account.ErrInvalidEmail):
		return http.StatusBadRequest, "e-mail inválido"
	case errors.Is(err, account.ErrInvalidNickname):
		return http.StatusBadRequest, invalidNicknameMessage
	case errors.Is(err, account.ErrSuspended):
		return http.StatusForbidden, suspendedMessage
	case errors.Is(err, account.ErrInvalidInvite):
		return http.StatusGone, invalidAccessKeyMessage
	default:
		return http.StatusInternalServerError, "não consegui mandar o e-mail de entrada agora; tente de novo em instantes"
	}
}

func (s *server) handleCode(w http.ResponseWriter, r *http.Request) {
	var p codeRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	addr, now := s.visitorNetwork(r), s.now()
	if s.wrongCodesByAddress.blocked(addr, now) {
		http.Error(w, "códigos errados demais; espere alguns minutos", http.StatusTooManyRequests)
		return
	}
	res, err := s.accounts.EnterCode(r.Context(), p.RequestID, p.PollSecret, p.Code)
	var wrong *account.WrongCodeError
	if errors.As(err, &wrong) {
		s.wrongCodesByAddress.fail(addr, now)
		s.wrongCodesByEmail.fail(wrong.Email, now)
		if wrong.Left == 0 {
			http.Error(w, "código errado muitas vezes; peça outro", http.StatusGone)
			return
		}
		http.Error(w, "código errado; confira o e-mail mais novo", http.StatusUnprocessableEntity)
		return
	}
	if s.requestFailed(w, err) {
		return
	}
	s.wrongCodesByEmail.clear(res.Account.Email, now)
	respondSession(w, res)
}

func respondSession(w http.ResponseWriter, res account.NewSession) {
	respond(w, sessionResponse{Status: sessionApproved, SessionToken: res.Token, Account: toAccountJSON(res.Account)})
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
	case errors.Is(err, account.ErrInvalidInvite):
		// Revoked, or its last signup taken, since the email was sent.
		http.Error(w, invalidAccessKeyMessage, http.StatusGone)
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
	if s.nicknameFailed(w, s.accounts.CheckNickname(ctx, a.ID, nickname)) {
		return
	}
	if s.rooms != nil && s.nicknameFailed(w, s.rooms.Rename(ctx, a.ID, nickname)) {
		return
	}
	a, err := s.accounts.SetNickname(ctx, a, nickname)
	if s.nicknameFailed(w, err) {
		return
	}
	s.roomEvents.Notify(rooms.SignalAccount, a.ID)
	respond(w, toAccountJSON(a))
}

func (s *server) nicknameFailed(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, account.ErrInvalidNickname):
		http.Error(w, invalidNicknameMessage, http.StatusBadRequest)
	case errors.Is(err, account.ErrNicknameTaken):
		http.Error(w, "outra pessoa já usa esse apelido ou um igual no endereço; escolha outro", http.StatusConflict)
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
		addr := s.visitorNetwork(r)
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
