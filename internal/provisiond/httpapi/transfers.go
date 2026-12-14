package httpapi

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/transfers"
)

type createTransferRequest struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

type claimTransferRequest struct {
	Code string `json:"code"`
}

type closeTransferRequest struct {
	Outcome string `json:"outcome"`
}

type transferPairingJSON struct {
	PubKey       string   `json:"pubkey"`
	Endpoint     string   `json:"endpoint,omitempty"`
	LANEndpoints []string `json:"lan_endpoints,omitempty"`
	Address      string   `json:"address"`
	PeerAddress  string   `json:"peer_address"`
	Secret       string   `json:"secret"`
}

type transferJSON struct {
	ID           string               `json:"id"`
	Code         string               `json:"code,omitempty"`
	State        string               `json:"state"`
	Role         string               `json:"role"`
	PeerNickname string               `json:"peer_nickname,omitempty"`
	Files        int                  `json:"files"`
	Bytes        int64                `json:"bytes"`
	ExpiresAt    string               `json:"expires_at"`
	Pairing      *transferPairingJSON `json:"pairing,omitempty"`
}

type transfersResponse struct {
	Transfers []transferJSON `json:"transfers"`
}

func (s *server) transferRoutes() map[string]http.Handler {
	session := func(h http.HandlerFunc) http.Handler {
		return s.requireSession(s.requireRooms(func(w http.ResponseWriter, r *http.Request) {
			if s.transfers == nil {
				http.Error(w, "transferências não estão habilitadas neste servidor", http.StatusNotFound)
				return
			}
			h(w, r)
		}))
	}
	return map[string]http.Handler{
		"GET /v2/transfers":              session(s.handleListTransfers),
		"POST /v2/transfers":             session(s.handleCreateTransfer),
		"POST /v2/transfers/claim":       session(s.handleClaimTransfer),
		"GET /v2/transfers/{id}":         session(s.handleGetTransfer),
		"POST /v2/transfers/{id}/accept": session(s.handleAcceptTransfer),
		"POST /v2/transfers/{id}/close":  session(s.handleCloseTransfer),
	}
}

const (
	roleSender   = "sender"
	roleReceiver = "receiver"
)

func transferParty(r *http.Request) transfers.Party {
	a := identityFrom(r.Context()).Account
	return transfers.Party{AccountID: a.ID, Nickname: a.Nickname}
}

func accountID(r *http.Request) string { return identityFrom(r.Context()).Account.ID }

func (s *server) handleListTransfers(w http.ResponseWriter, r *http.Request) {
	views := s.transfers.List(accountID(r))
	out := transfersResponse{Transfers: make([]transferJSON, len(views))}
	for i, v := range views {
		out.Transfers[i] = toTransferJSON(v)
	}
	respond(w, out)
}

func (s *server) handleCreateTransfer(w http.ResponseWriter, r *http.Request) {
	var p createTransferRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	s.respondTransfer(w, func() (transfers.View, error) { return s.transfers.Create(transferParty(r), p.Files, p.Bytes) })
}

func (s *server) handleClaimTransfer(w http.ResponseWriter, r *http.Request) {
	var p claimTransferRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	s.respondTransfer(w, func() (transfers.View, error) { return s.transfers.Claim(transferParty(r), p.Code) })
}

func (s *server) handleGetTransfer(w http.ResponseWriter, r *http.Request) {
	s.respondTransfer(w, func() (transfers.View, error) {
		return s.transfers.Get(accountID(r), r.PathValue("id"))
	})
}

func (s *server) handleAcceptTransfer(w http.ResponseWriter, r *http.Request) {
	s.respondTransfer(w, func() (transfers.View, error) {
		return s.transfers.Accept(accountID(r), r.PathValue("id"))
	})
}

func (s *server) handleCloseTransfer(w http.ResponseWriter, r *http.Request) {
	var p closeTransferRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	s.respondTransfer(w, func() (transfers.View, error) {
		return s.transfers.Close(accountID(r), r.PathValue("id"), transfers.State(p.Outcome))
	})
}

func (s *server) respondTransfer(w http.ResponseWriter, f func() (transfers.View, error)) {
	v, err := f()
	if err != nil {
		status, message := transferFailure(err)
		http.Error(w, message, status)
		return
	}
	respond(w, toTransferJSON(v))
}

func transferFailure(err error) (int, string) {
	switch {
	case errors.Is(err, transfers.ErrNoConnection):
		return http.StatusConflict, "ligue a rede das salas para transferir arquivos"
	case errors.Is(err, transfers.ErrPeerGone):
		return http.StatusConflict, "quem envia saiu da rede das salas"
	case errors.Is(err, transfers.ErrTooManyOffers):
		return http.StatusTooManyRequests, fmt.Sprintf("você já tem %d envios esperando; cancele um para começar outro", transfers.MaxOpenOffers)
	case errors.Is(err, transfers.ErrTooManyTries):
		return http.StatusTooManyRequests, "códigos errados demais; espere um pouco e tente de novo"
	case errors.Is(err, transfers.ErrCodeNotFound):
		return http.StatusNotFound, "código inválido ou expirado"
	case errors.Is(err, transfers.ErrOwnCode):
		return http.StatusConflict, "esse é o código do seu próprio envio"
	case errors.Is(err, transfers.ErrNotFound):
		return http.StatusNotFound, "transferência não encontrada"
	case errors.Is(err, transfers.ErrEnded):
		return http.StatusConflict, "essa transferência já terminou"
	case errors.Is(err, transfers.ErrInvalidOffer), errors.Is(err, transfers.ErrInvalidOutcome):
		return http.StatusBadRequest, "pedido malformado"
	case errors.Is(err, transfers.ErrNoPairAddress):
		return http.StatusServiceUnavailable, "transferências demais ao mesmo tempo; tente de novo em instantes"
	}
	log.Printf("transfers: %v", err)
	return http.StatusInternalServerError, "não consegui concluir a transferência agora; tente de novo"
}

func toTransferJSON(v transfers.View) transferJSON {
	out := transferJSON{
		ID: v.ID, Code: v.Code, State: string(v.State), Role: roleReceiver, PeerNickname: v.Peer.Nickname,
		Files: v.Files, Bytes: v.Bytes, ExpiresAt: v.ExpiresAt.UTC().Format(time.RFC3339),
	}
	if v.Sender {
		out.Role = roleSender
	}
	if p := v.Pairing; p != nil {
		out.Pairing = &transferPairingJSON{
			PubKey: p.PubKey, Endpoint: p.Endpoint, LANEndpoints: p.LANEndpoints,
			Address: p.Address.String(), PeerAddress: p.PeerAddress.String(), Secret: p.Secret,
		}
	}
	return out
}
