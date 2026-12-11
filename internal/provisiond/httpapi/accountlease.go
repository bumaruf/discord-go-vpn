package httpapi

import (
	"log"
	"net/http"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/lease"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
)

// defaultAccountMaxLeases caps an account's simultaneous Discord tunnels.
const defaultAccountMaxLeases = 5

type accountLeaseRequest struct {
	PubKey string `json:"pubkey"`
	Label  string `json:"label"`
	OSUser string `json:"os_user"`
}

type leaseIDRequest struct {
	ID string `json:"id"`
}

func (s *server) accountLeaseRoutes() map[string]http.Handler {
	return map[string]http.Handler{
		"POST /v2/lease":   s.requireSession(http.HandlerFunc(s.handleAccountAcquire)),
		"POST /v2/renew":   s.requireSession(http.HandlerFunc(s.handleAccountRenew)),
		"POST /v2/release": s.requireSession(http.HandlerFunc(s.handleAccountRelease)),
	}
}

func (s *server) handleAccountAcquire(w http.ResponseWriter, r *http.Request) {
	var p accountLeaseRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	a := identityFrom(r.Context()).Account
	owner := leaseOwner{key: lease.AccountOwner(a.ID), maxLeases: defaultAccountMaxLeases, accountID: a.ID}
	s.grantLease(w, r, owner, p.PubKey, p.Label, p.OSUser)
}

func (s *server) handleAccountRenew(w http.ResponseWriter, r *http.Request) {
	var p leaseIDRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	if !s.registry.Renew(p.ID, lease.AccountOwner(identityFrom(r.Context()).Account.ID)) {
		http.Error(w, "acesso expirado", http.StatusGone)
		return
	}
	respond(w, currentLeaseTTL())
}

func (s *server) handleAccountRelease(w http.ResponseWriter, r *http.Request) {
	var p leaseIDRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	if l, ok := s.registry.Release(p.ID, lease.AccountOwner(identityFrom(r.Context()).Account.ID)); ok {
		log.Printf("lease released: %s", wireguard.ShortKey(l.PubKey))
	}
	respond(w, map[string]bool{"ok": true})
}
