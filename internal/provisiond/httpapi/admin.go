package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/store"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
)

type actionResponse struct {
	OK         bool   `json:"ok"`
	Message    string `json:"message"`
	Affected   int    `json:"affected"`
	ExecutedAt string `json:"executed_at"`
}

// handleDisconnect removes one lease; the client may lease again with the same invite.
func (s *server) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	l, ok := s.registry.Disconnect(r.PathValue("id"))
	if !ok {
		// The lease may have expired between the panel loading and the click.
		s.respondAction(w, actionResponse{OK: true, Message: "esse acesso já não existia"})
		return
	}

	log.Printf("panel: lease %s disconnected", wireguard.ShortKey(l.PubKey))
	s.respondAction(w, actionResponse{OK: true, Message: "Acesso derrubado", Affected: 1})
}

func (s *server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	s.setInviteStatus(w, r, store.InviteRevoked, "Convite revogado", func(ctx context.Context, inviteID string) error {
		return s.store.RevokeInvite(ctx, inviteID, s.now())
	})
}

func (s *server) handleReactivate(w http.ResponseWriter, r *http.Request) {
	s.setInviteStatus(w, r, store.InviteActive, "Convite reativado", func(ctx context.Context, inviteID string) error {
		return s.store.ReactivateInvite(ctx, inviteID)
	})
}

// setInviteStatus stores the new status, then drops the invite from the auth cache, then, on
// revoke, disconnects its leases. That order makes a revoke take effect at once: clients
// can't lease again between the steps.
func (s *server) setInviteStatus(w http.ResponseWriter, r *http.Request, status, message string, update func(ctx context.Context, inviteID string) error) {
	inviteID := r.PathValue("id")
	if s.store == nil {
		http.Error(w, "sem banco: não há convites neste servidor", http.StatusServiceUnavailable)
		return
	}

	err := update(r.Context(), inviteID)
	if errors.Is(err, store.ErrInvalidInviteID) {
		http.Error(w, "convite inválido", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "não consegui atualizar o convite", http.StatusInternalServerError)
		return
	}

	s.auth.Invalidate(inviteID)

	disconnected := 0
	if status == store.InviteRevoked {
		disconnected = s.registry.DisconnectInvite(inviteID)
	}

	log.Printf("panel: invite %s is now %s (%d leases disconnected)", inviteID, status, disconnected)
	s.respondAction(w, actionResponse{OK: true, Message: message, Affected: disconnected})
}

// handleBlockDevice stores the block before disconnecting, so the device can't lease again
// between the steps.
func (s *server) handleBlockDevice(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	var blocked store.Device
	if !s.updateDevice(w, func() (found bool, err error) {
		blocked, found, err = s.store.BlockDevice(r.Context(), deviceID, s.now())
		return found, err
	}) {
		return
	}

	disconnected := s.registry.DisconnectDevice(deviceID) + s.dropRoomConnection(blocked)
	log.Printf("panel: device %s blocked (%d leases and room connections disconnected)", deviceID, disconnected)
	s.respondAction(w, actionResponse{OK: true, Message: "Dispositivo bloqueado", Affected: disconnected})
}

// dropRoomConnection ends the account's room connection when the blocked device holds it, and
// reports how many it ended.
func (s *server) dropRoomConnection(d store.Device) int {
	if s.roomConns == nil || d.AccountID == "" {
		return 0
	}
	conn, ok := s.roomConns.Get(d.AccountID)
	if !ok || !strings.EqualFold(conn.Label, d.Label) {
		return 0
	}
	s.roomConns.DisconnectAccount(d.AccountID)
	return 1
}

func (s *server) handleUnblockDevice(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	if !s.updateDevice(w, func() (bool, error) { return s.store.UnblockDevice(r.Context(), deviceID) }) {
		return
	}

	log.Printf("panel: device %s unblocked", deviceID)
	s.respondAction(w, actionResponse{OK: true, Message: "Dispositivo desbloqueado"})
}

// updateDevice answers the request itself, and reports false, when update didn't reach a device.
func (s *server) updateDevice(w http.ResponseWriter, update func() (found bool, err error)) bool {
	if s.store == nil {
		http.Error(w, "sem banco: não há dispositivos neste servidor", http.StatusServiceUnavailable)
		return false
	}

	found, err := update()
	if err != nil {
		log.Printf("panel: updating device: %v", err)
		http.Error(w, "não consegui atualizar o dispositivo", http.StatusInternalServerError)
		return false
	}
	if !found {
		// Not 404, which panels before 2026-12-14 read as the admin routes being disabled.
		http.Error(w, "dispositivo não encontrado", http.StatusBadRequest)
		return false
	}
	return true
}

func (s *server) respondAction(w http.ResponseWriter, resp actionResponse) {
	resp.ExecutedAt = s.now().UTC().Format(time.RFC3339)
	respond(w, resp)
}
