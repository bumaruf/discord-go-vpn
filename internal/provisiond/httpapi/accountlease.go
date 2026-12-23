package httpapi

import (
	"log"
	"net/http"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
)

type leaseIDRequest struct {
	ID string `json:"id"`
}

func (s *server) accountLeaseRoutes() map[string]http.Handler {
	return map[string]http.Handler{
		"POST /v2/lease":   s.requireSession(http.HandlerFunc(s.handleAcquire)),
		"POST /v2/renew":   s.requireSession(http.HandlerFunc(s.handleRenew)),
		"POST /v2/release": s.requireSession(http.HandlerFunc(s.handleRelease)),
	}
}

func (s *server) handleRenew(w http.ResponseWriter, r *http.Request) {
	var p leaseIDRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	if !s.registry.Renew(p.ID, identityFrom(r.Context()).Account.ID) {
		http.Error(w, "acesso expirado", http.StatusGone)
		return
	}
	respond(w, currentLeaseTTL())
}

func (s *server) handleRelease(w http.ResponseWriter, r *http.Request) {
	var p leaseIDRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	if l, ok := s.registry.Release(p.ID, identityFrom(r.Context()).Account.ID); ok {
		log.Printf("lease released: %s", wireguard.ShortKey(l.PubKey))
	}
	respond(w, map[string]bool{"ok": true})
}
