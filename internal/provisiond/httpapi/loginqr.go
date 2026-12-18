package httpapi

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
)

type loginQRResponse struct {
	Code      string `json:"code"`
	ExpiresAt string `json:"expires_at"`
}

type loginQRRedeemRequest struct {
	Code       string `json:"code"`
	DeviceName string `json:"device_name"`
}

func (s *server) loginQRRoutes() map[string]http.Handler {
	return map[string]http.Handler{
		"POST /v2/auth/login-qr":        s.requireSession(http.HandlerFunc(s.handleCreateLoginQR)),
		"POST /v2/auth/login-qr/redeem": http.HandlerFunc(s.handleRedeemLoginQR),
	}
}

func (s *server) handleCreateLoginQR(w http.ResponseWriter, r *http.Request) {
	qr, err := s.accounts.CreateLoginQR(r.Context(), identityFrom(r.Context()).Account.ID)
	if err != nil {
		log.Printf("creating a login QR: %v", err)
		http.Error(w, accountLookupFailedMessage, http.StatusServiceUnavailable)
		return
	}
	respond(w, loginQRResponse{Code: qr.Code, ExpiresAt: qr.ExpiresAt.UTC().Format(time.RFC3339)})
}

// handleRedeemLoginQR answers like an approved poll, so the phone keeps the session the same way.
func (s *server) handleRedeemLoginQR(w http.ResponseWriter, r *http.Request) {
	var p loginQRRedeemRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	addr := s.visitorAddr(r)
	if s.guesses.loginQRs.blocked(addr, s.now()) {
		http.Error(w, "tentativas demais com um QR de entrada inválido; tente de novo em um minuto", http.StatusTooManyRequests)
		return
	}
	res, err := s.accounts.RedeemLoginQR(r.Context(), p.Code, cleanLabel(p.DeviceName))
	switch {
	case errors.Is(err, account.ErrLoginQRGone):
		s.guesses.loginQRs.fail(addr, s.now())
		http.Error(w, "este QR de entrada venceu ou já foi usado; mostre outro no PC", http.StatusGone)
		return
	case s.requestFailed(w, err):
		return
	}
	a := toAccountJSON(res.Account)
	respond(w, pollResponse{Status: pollApproved, SessionToken: res.Token, Account: &a})
}
