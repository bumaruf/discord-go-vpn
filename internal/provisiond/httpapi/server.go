package httpapi

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/auth"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/config"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/lease"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/links"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/live"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/metrics"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/settings"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/store"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
)

const (
	leaseFailedMessage   = "não consegui criar o acesso"
	noFreeAddressMessage = "o servidor está sem vagas no momento; tente de novo em alguns minutos"
	// inviteLookupFailedMessage answers a 503 instead of a refusal, so the client retries.
	inviteLookupFailedMessage = "não consegui verificar o convite agora; tente de novo em instantes"
	legacyEndedMessage        = "a versão antiga do Shade não conecta mais; feche e abra o Shade para atualizar, ou baixe a versão nova, e entre com o seu e-mail"
	deviceBlockedMessage      = "este dispositivo foi bloqueado pelo administrador"
)

type server struct {
	registry *lease.Registry
	wg       wireguard.Interface

	endpoint  string
	dns       string
	publicKey string

	config config.Config
	now    func() time.Time
	random io.Reader

	store store.Store     // nil without a database
	data  store.PanelData // nil without a database
	usage usageCache

	collector *metrics.Collector
	hub       *live.Hub
	auth      *auth.Authenticator
	guesses   guessLimits

	accounts *account.Service // nil without a database
	// nicknames is held for writing while a nickname changes, and for reading while someone enters
	// a room with theirs, which would otherwise keep the old one.
	nicknames    sync.RWMutex
	legacyCutoff time.Time // zero keeps dgv1_ tokens connecting

	admin    store.AdminData // nil without a database
	settings *settings.Service

	rooms           *rooms.Service // nil without rooms
	roomConns       *rooms.Connections
	roomEvents      *rooms.Broker
	roomsEndpoint   string
	roomsPublicKey  string
	loginsByEmail   windowLimiter
	loginsByAddress windowLimiter

	wrongCodesByAddress windowLimiter
	wrongCodesByEmail   windowLimiter

	links      *links.Service
	linkOffers windowLimiter
}

// Options holds what the routes are served from.
type Options struct {
	Config    config.Config
	Registry  *lease.Registry
	WireGuard wireguard.Interface
	Store     store.Store     // nil without a database
	PanelData store.PanelData // nil without a database
	Collector *metrics.Collector
	Hub       *live.Hub
	Auth      *auth.Authenticator
	Accounts  *account.Service // nil without a database
	// LegacyCutoff is when invite tokens stop connecting, though they still give a sign-up pass;
	// zero keeps them.
	LegacyCutoff time.Time
	AdminData    store.AdminData // nil without a database
	Settings     *settings.Service
	// Rooms and RoomConnections are nil on a server without wg1.
	Rooms           *rooms.Service
	RoomConnections *rooms.Connections
	RoomEvents      *rooms.Broker
	Links           *links.Service
	RoomsEndpoint   string
	RoomsPublicKey  string
	Endpoint        string
	DNS             string
	PublicKey       string
	Reports         *errorreport.Reporter // nil reports nothing
}

// New returns the handler of every provisiond route.
func New(o Options) http.Handler {
	s := &server{
		registry:  o.Registry,
		wg:        o.WireGuard,
		endpoint:  o.Endpoint,
		dns:       o.DNS,
		publicKey: o.PublicKey,
		config:    o.Config,
		now:       time.Now,
		random:    rand.Reader,
		store:     o.Store,
		data:      o.PanelData,
		collector: o.Collector,
		hub:       o.Hub,
		auth:      o.Auth,
		accounts:  o.Accounts,

		legacyCutoff: o.LegacyCutoff,
		admin:        o.AdminData,
		settings:     o.Settings,

		rooms:          o.Rooms,
		roomConns:      o.RoomConnections,
		roomEvents:     o.RoomEvents,
		roomsEndpoint:  o.RoomsEndpoint,
		roomsPublicKey: o.RoomsPublicKey,

		loginsByEmail:   windowLimiter{max: loginsPerEmail, window: loginWindow},
		loginsByAddress: windowLimiter{max: loginsPerAddress, window: loginWindow},

		wrongCodesByAddress: windowLimiter{max: wrongCodesPerAddress, window: loginWindow},
		wrongCodesByEmail:   windowLimiter{max: wrongCodesPerEmail, window: wrongCodesWindow},

		links:      o.Links,
		linkOffers: windowLimiter{max: linkOffersPerVisitor, window: linkOfferWindow},
	}
	return reportPanics(o.Reports, s.routes())
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /lease", s.handleAcquire)
	mux.HandleFunc("POST /renew", s.handleRenew)
	mux.HandleFunc("POST /release", s.handleRelease)
	mux.HandleFunc("GET /health", s.handleHealth)
	// Caddy publishes only /v2 and /admin; this is what the uptime monitor asks.
	mux.HandleFunc("GET /v2/health", s.handleHealth)
	stream := live.NewHandler(s.config.LiveSecret, s.config.PanelOrigin, s.now, s.collector, s.hub)
	requireLiveSecret := requireSecret(s.config.LiveSecret, "o stream não está habilitado neste servidor")
	handleGroup(mux, func(next http.Handler) http.Handler { return requireLiveSecret(stream.AllowPanelOrigin(next)) }, map[string]http.Handler{
		"OPTIONS /admin/live": http.HandlerFunc(live.Preflight),
		"GET /admin/live":     http.HandlerFunc(stream.Stream),
	})

	panelSecret := requireBearer(s.config.PanelSecret, "secret inválida")
	requirePanelSecret := requireSecret(s.config.PanelSecret, "as ações do painel não estão habilitadas neste servidor")
	panelRoutes := map[string]http.Handler{
		"POST /admin/leases/{id}/disconnect":  panelSecret(http.HandlerFunc(s.handleDisconnect)),
		"POST /admin/devices/{id}/block":      panelSecret(http.HandlerFunc(s.handleBlockDevice)),
		"POST /admin/devices/{id}/unblock":    panelSecret(http.HandlerFunc(s.handleUnblockDevice)),
		"POST /admin/invites/{id}/revoke":     panelSecret(http.HandlerFunc(s.handleRevoke)),
		"POST /admin/invites/{id}/reactivate": panelSecret(http.HandlerFunc(s.handleReactivate)),
		"GET /admin/invites":                  panelSecret(http.HandlerFunc(s.handleListInvites)),
		"POST /admin/invites":                 panelSecret(http.HandlerFunc(s.handleCreateInvite)),
		"DELETE /admin/invites/{id}":          panelSecret(http.HandlerFunc(s.handleDeleteInvite)),
		"PUT /admin/invites/{id}/max-leases":  panelSecret(http.HandlerFunc(s.handleSetInviteMaxLeases)),
		"GET /admin/devices":                  panelSecret(http.HandlerFunc(s.handleListDevices)),
		"GET /admin/usage":                    panelSecret(http.HandlerFunc(s.handleUsage)),
		"POST /admin/audit":                   panelSecret(http.HandlerFunc(s.handleAudit)),
	}
	maps.Copy(panelRoutes, s.adminV2Routes(panelSecret))
	handleGroup(mux, requirePanelSecret, panelRoutes)
	s.accountRoutes(mux)
	return mux
}

type acquireRequest struct {
	Token  string `json:"token"`
	PubKey string `json:"pubkey"`
	Label  string `json:"label"`
	OSUser string `json:"os_user"`
}

type acquireResponse struct {
	ID        string `json:"id"`
	Address   string `json:"address"`
	DNS       string `json:"dns"`
	ServerPub string `json:"server_pubkey"`
	Endpoint  string `json:"endpoint"`
	leaseTTL
}

type leaseTTL struct {
	Seconds int `json:"ttl_seconds"`
}

func currentLeaseTTL() leaseTTL {
	return leaseTTL{Seconds: int(lease.TTL.Seconds())}
}

func (s *server) handleAcquire(w http.ResponseWriter, r *http.Request) {
	var p acquireRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	invite, ok := s.identifyLeaseInvite(w, r, p.Token, "convite inválido ou revogado")
	if !ok {
		return
	}
	s.grantLease(w, r, leaseOwner{key: invite.ID, maxLeases: invite.MaxLeases, inviteID: invite.ID}, p.PubKey, p.Label, p.OSUser)
}

// leaseOwner is who a new lease is for: a legacy invite, or an account (accountID set).
type leaseOwner struct {
	key       string
	maxLeases int
	inviteID  string
	accountID string
}

func (s *server) grantLease(w http.ResponseWriter, r *http.Request, owner leaseOwner, pubKey, label, osUser string) {
	if !validKey(pubKey) {
		http.Error(w, "chave pública inválida", http.StatusBadRequest)
		return
	}

	id, err := newID(s.random)
	if err != nil {
		log.Printf("generating lease id: %v", err)
		http.Error(w, leaseFailedMessage, http.StatusInternalServerError)
		return
	}

	device := store.Device{InviteID: owner.inviteID, AccountID: owner.accountID, Label: cleanLabel(label), OSUser: cleanLabel(osUser)}

	// The request's address, since the peer's endpoint only shows up after its first handshake.
	device.Origin = clientAddr(r)

	if s.deviceBlocked(r.Context(), device) {
		// Not 401 or 403, which make the client discard its saved token.
		http.Error(w, deviceBlockedMessage, http.StatusLocked)
		return
	}

	ip, err := s.registry.Reserve(pubKey, owner.key, owner.maxLeases)
	if err != nil {
		status, message := reserveFailure(err, owner.accountID != "")
		http.Error(w, message, status)
		return
	}

	// Registering waits on Mongo, so it runs outside the registry's lock, and only once
	// nothing can refuse the lease: a refused request must not count as a device access.
	deviceID := s.registerDevice(r.Context(), device)

	s.registry.Grant(id, lease.Lease{
		PubKey:    pubKey,
		IP:        ip,
		Label:     device.Label,
		OSUser:    device.OSUser,
		InviteID:  owner.inviteID,
		AccountID: owner.accountID,
		DeviceID:  deviceID,
	})
	log.Printf("lease granted: %s at %s", wireguard.ShortKey(pubKey), ip)

	respond(w, acquireResponse{
		ID:        id,
		Address:   ip + "/32",
		DNS:       s.dns,
		ServerPub: s.publicKey,
		Endpoint:  s.endpoint,
		leaseTTL:  currentLeaseTTL(),
	})
}

type idRequest struct {
	Token string `json:"token"`
	ID    string `json:"id"`
}

func (s *server) handleRenew(w http.ResponseWriter, r *http.Request) {
	var p idRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	// Renewing checks the token again, so a revoked invite's lease expires within one TTL
	// even if nobody disconnects it.
	invite, ok := s.identifyLeaseInvite(w, r, p.Token, "token inválido")
	if !ok {
		return
	}

	if !s.registry.Renew(p.ID, invite.ID) {
		http.Error(w, "acesso expirado", http.StatusGone)
		return
	}
	respond(w, currentLeaseTTL())
}

func (s *server) handleRelease(w http.ResponseWriter, r *http.Request) {
	var p idRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	invite, ok := s.identifyLeaseInvite(w, r, p.Token, "token inválido")
	if !ok {
		return
	}

	if l, ok := s.registry.Release(p.ID, invite.ID); ok {
		log.Printf("lease released: %s", wireguard.ShortKey(l.PubKey))
	}
	respond(w, map[string]bool{"ok": true})
}

// handleHealth leaves the database out: a new process can't fix an Atlas outage, so the
// deploy would roll back a good image for nothing.
func (s *server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	if _, err := s.wg.Dump(); err != nil {
		log.Printf("health check: reading the WireGuard interface: %v", err)
		http.Error(w, "wireguard interface unavailable", http.StatusServiceUnavailable)
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (s *server) legacyPassed() bool {
	return !s.legacyCutoff.IsZero() && !s.now().Before(s.legacyCutoff)
}

// identifyLeaseInvite is identifyInvite for the tunnel, which v1 tokens lose at the cutoff.
func (s *server) identifyLeaseInvite(w http.ResponseWriter, r *http.Request, token, refusal string) (invite auth.Invite, ok bool) {
	if s.legacyPassed() {
		// Not 401 or 403, which make v1 discard the token the person still signs up with. A 410 on
		// a renewal also ends the v1 session at once, instead of after three failed ones.
		http.Error(w, legacyEndedMessage, http.StatusGone)
		return auth.Invite{}, false
	}
	return s.identifyInvite(w, r, token, refusal)
}

// identifyInvite resolves token to its invite. When it can't, it answers 401 with refusal,
// 503 when the database couldn't answer, or 429 to an address refused too often.
func (s *server) identifyInvite(w http.ResponseWriter, r *http.Request, token, refusal string) (invite auth.Invite, ok bool) {
	addr := s.visitorNetwork(r)
	if s.guesses.connectionTokens.blocked(addr, s.now()) {
		http.Error(w, "tentativas demais com um token inválido; tente de novo em um minuto", http.StatusTooManyRequests)
		return auth.Invite{}, false
	}

	invite, ok, err := s.auth.Identify(r.Context(), token)
	if err != nil {
		log.Printf("invite lookup failed: %v", err)
		http.Error(w, inviteLookupFailedMessage, http.StatusServiceUnavailable)
		return auth.Invite{}, false
	}
	if !ok {
		s.guesses.connectionTokens.fail(addr, s.now())
		http.Error(w, refusal, http.StatusUnauthorized)
	}
	return invite, ok
}

// reserveFailure maps a refused reservation to its status and the message the client reads.
func reserveFailure(err error, byAccount bool) (status int, message string) {
	switch {
	case errors.Is(err, lease.ErrLimitReached):
		return http.StatusTooManyRequests, "limite de acessos simultâneos atingido"
	case errors.Is(err, lease.ErrInviteLimitReached) && byAccount:
		return http.StatusTooManyRequests, "sua conta já está conectada no limite de dispositivos; desconecte um deles"
	case errors.Is(err, lease.ErrInviteLimitReached):
		return http.StatusTooManyRequests, "este convite já está no limite de conexões simultâneas"
	case errors.Is(err, lease.ErrNoFreeAddress):
		return http.StatusServiceUnavailable, noFreeAddressMessage
	default:
		return http.StatusInternalServerError, leaseFailedMessage
	}
}

// cleanLabel drops control characters and caps the label at 32 bytes, since it ends up in
// logs and on the panel. An empty label is valid: older clients send none.
func cleanLabel(raw string) string {
	const maxLabel = 32

	var b strings.Builder
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
		if b.Len() >= maxLabel {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// hostOf strips the port from "ip:port", returning address unchanged when it has none.
func hostOf(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return address
	}
	return host
}

func validKey(pub string) bool {
	// Strict refuses nonzero padding bits, so a key has one spelling and string comparisons hold.
	raw, err := base64.StdEncoding.Strict().DecodeString(pub)
	return err == nil && len(raw) == 32
}

func newID(random io.Reader) (string, error) {
	b := make([]byte, 16)
	if _, err := io.ReadFull(random, b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func decodeRequest(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeRequestUpTo(4096, w, r, dst)
}

func decodeRequestUpTo(maxBytes int64, w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes)).Decode(dst); err != nil {
		http.Error(w, "pedido malformado", http.StatusBadRequest)
		return false
	}
	return true
}

func respond(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}
