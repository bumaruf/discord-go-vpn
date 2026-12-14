package httpapi

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/settings"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/store"
)

const (
	accountsLimit = 1000
	// signupCodeAlphabet leaves out letters and digits that read alike, as room codes do.
	signupCodeAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	signupCodeLength   = 10
)

type createSignupLinkRequest struct {
	Label      string  `json:"label"`
	Kind       string  `json:"kind"`
	MaxSignups *int    `json:"max_signups"`
	ExpiresAt  *string `json:"expires_at"`
	CreatedBy  string  `json:"created_by"`
}

type signupLinkResponse struct {
	actionResponse
	Code string `json:"code"`
}

type adminAccountJSON struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Nickname  string `json:"nickname"`
	Role      string `json:"role"`
	Status    string `json:"status"`
	InviteID  string `json:"invite_id,omitempty"`
	CreatedAt string `json:"created_at"`
	// Rooms says whether the account's app is connected to its rooms now.
	Rooms bool `json:"rooms_online"`
}

type adminAccountsResponse struct {
	Accounts []adminAccountJSON `json:"accounts"`
}

type roleRequest struct {
	Role string `json:"role"`
}

type overviewResponse struct {
	Accounts        int `json:"accounts"`
	Rooms           int `json:"rooms"`
	RoomConnections int `json:"room_connections"`
	DirectPaths     int `json:"direct_paths"`
	// LegacyCutoff is null while v1 connection tokens have no end date.
	LegacyCutoff *time.Time `json:"legacy_cutoff"`
}

type signupLinkInfo struct {
	Label string `json:"label"`
}

func (s *server) adminV2Routes(secret func(http.Handler) http.Handler) map[string]http.Handler {
	h := func(f http.HandlerFunc) http.Handler { return secret(f) }
	return map[string]http.Handler{
		"POST /admin/signup-links":           h(s.handleCreateSignupLink),
		"GET /admin/accounts":                h(s.handleListAccounts),
		"POST /admin/accounts/{id}/suspend":  h(s.handleSuspendAccount),
		"POST /admin/accounts/{id}/activate": h(s.handleActivateAccount),
		"PUT /admin/accounts/{id}/role":      h(s.handleSetAccountRole),
		"GET /admin/rooms":                   h(s.requireRooms(s.handleAdminRooms)),
		"DELETE /admin/rooms/{id}":           h(s.requireRooms(s.handleAdminDeleteRoom)),
		"GET /admin/settings":                h(s.handleGetSettings),
		"PUT /admin/settings":                h(s.handleSaveSettings),
		"GET /admin/overview":                h(s.handleOverview),
	}
}

func (s *server) adminStore(w http.ResponseWriter) (store.AdminData, bool) {
	if s.admin == nil || s.accounts == nil {
		http.Error(w, noDatabaseMessage, http.StatusServiceUnavailable)
		return nil, false
	}
	return s.admin, true
}

func (s *server) handleCreateSignupLink(w http.ResponseWriter, r *http.Request) {
	var p createSignupLinkRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	var expiresAt *time.Time
	if p.ExpiresAt != nil {
		t, err := time.Parse(time.RFC3339, *p.ExpiresAt)
		if err != nil || !t.After(s.now()) {
			http.Error(w, "a validade precisa ser uma data no futuro", http.StatusBadRequest)
			return
		}
		expiresAt = &t
	}
	if p.Label == "" || utf8.RuneCountInString(p.Label) > inviteLabelMax || p.CreatedBy == "" ||
		!slices.Contains([]string{store.InviteIndividual, store.InviteGlobal}, p.Kind) ||
		(p.MaxSignups != nil && *p.MaxSignups < 1) {
		http.Error(w, "convite inválido", http.StatusBadRequest)
		return
	}
	if p.Kind == store.InviteIndividual {
		one := 1
		p.MaxSignups = &one
	}
	data, ok := s.adminStore(w)
	if !ok {
		return
	}

	for range 5 {
		code, err := randomCode(signupCodeAlphabet, signupCodeLength)
		if err != nil {
			http.Error(w, "não consegui gerar o código", http.StatusInternalServerError)
			return
		}
		err = data.InsertSignupLink(r.Context(), store.NewSignupLink{
			Label: p.Label, Kind: p.Kind, Code: code, MaxSignups: p.MaxSignups, ExpiresAt: expiresAt,
			CreatedBy: p.CreatedBy, CreatedAt: s.now(),
		})
		if errors.Is(err, store.ErrDuplicate) {
			continue
		}
		if err != nil {
			databaseFailed(w, "creating a signup link", err)
			return
		}
		resp := signupLinkResponse{actionResponse: actionResponse{OK: true, Message: "Convite criado", Affected: 1}, Code: code}
		resp.ExecutedAt = formatTime(s.now())
		respond(w, resp)
		return
	}
	http.Error(w, "não consegui gerar um código livre", http.StatusInternalServerError)
}

func (s *server) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	data, ok := s.adminStore(w)
	if !ok {
		return
	}
	list, err := data.ListAccounts(r.Context(), accountsLimit)
	if err != nil {
		databaseFailed(w, "listing accounts", err)
		return
	}
	resp := adminAccountsResponse{Accounts: make([]adminAccountJSON, len(list))}
	for i, a := range list {
		online := false
		if s.roomConns != nil {
			_, online = s.roomConns.Get(a.ID)
		}
		resp.Accounts[i] = adminAccountJSON{
			ID: a.ID, Email: a.Email, Nickname: a.Nickname, Role: s.accounts.EffectiveRole(a),
			Status: a.Status, InviteID: a.InviteID, CreatedAt: formatTime(a.CreatedAt), Rooms: online,
		}
	}
	respond(w, resp)
}

// handleSuspendAccount stores the status, drops the account's cached sessions and then its
// tunnels, so the app can't open new ones between the steps.
func (s *server) handleSuspendAccount(w http.ResponseWriter, r *http.Request) {
	s.setAccountStatus(w, r, account.StatusSuspended, "Conta suspensa")
}

func (s *server) handleActivateAccount(w http.ResponseWriter, r *http.Request) {
	s.setAccountStatus(w, r, account.StatusActive, "Conta reativada")
}

func (s *server) setAccountStatus(w http.ResponseWriter, r *http.Request, status, message string) {
	data, ok := s.adminStore(w)
	if !ok {
		return
	}
	id := r.PathValue("id")
	found, err := data.SetAccountStatus(r.Context(), id, status)
	if err != nil {
		databaseFailed(w, "setting an account's status", err)
		return
	}
	if !found {
		http.Error(w, "essa conta não existe", http.StatusNotFound)
		return
	}
	s.accounts.InvalidateAccount(id)
	affected := 0
	if status == account.StatusSuspended {
		affected = s.registry.DisconnectAccount(id)
		if s.roomConns != nil {
			if _, connected := s.roomConns.Get(id); connected {
				s.roomConns.DisconnectAccount(id)
				affected++
			}
		}
	}
	log.Printf("panel: account %s is now %s (%d connections dropped)", id, status, affected)
	s.respondAction(w, actionResponse{OK: true, Message: message, Affected: affected})
}

func (s *server) handleSetAccountRole(w http.ResponseWriter, r *http.Request) {
	var p roleRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	if p.Role != account.RoleUser && p.Role != account.RoleAdmin {
		http.Error(w, "papel inválido", http.StatusBadRequest)
		return
	}
	data, ok := s.adminStore(w)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if p.Role == account.RoleUser {
		pinned, err := s.accounts.AdminByEnvironment(r.Context(), id)
		if err != nil {
			databaseFailed(w, "looking up an account", err)
			return
		}
		if pinned {
			http.Error(w, "essa conta é administradora pelo ADMIN_EMAILS do servidor; tire o e-mail de lá para mudar o papel", http.StatusConflict)
			return
		}
	}
	found, err := data.SetAccountRole(r.Context(), id, p.Role)
	if err != nil {
		databaseFailed(w, "setting an account's role", err)
		return
	}
	if !found {
		http.Error(w, "essa conta não existe", http.StatusNotFound)
		return
	}
	s.accounts.InvalidateAccount(id)
	s.respondAction(w, actionResponse{OK: true, Message: "Papel alterado", Affected: 1})
}

func (s *server) handleAdminRooms(w http.ResponseWriter, r *http.Request) {
	all, err := s.rooms.All(r.Context())
	if s.roomFailed(w, err) {
		return
	}
	out := roomsResponse{Rooms: make([]roomJSON, len(all))}
	for i, room := range all {
		out.Rooms[i] = s.toRoomJSON(room)
	}
	respond(w, out)
}

func (s *server) handleAdminDeleteRoom(w http.ResponseWriter, r *http.Request) {
	err := s.rooms.ForceDelete(r.Context(), r.PathValue("id"))
	if errors.Is(err, rooms.ErrNotFound) {
		http.Error(w, "essa sala não existe mais", http.StatusNotFound)
		return
	}
	if s.roomFailed(w, err) {
		return
	}
	s.respondAction(w, actionResponse{OK: true, Message: "Sala apagada", Affected: 1})
}

func (s *server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	respond(w, s.settings.Current(r.Context()))
}

func (s *server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var p settings.Settings
	if !decodeRequest(w, r, &p) {
		return
	}
	err := s.settings.Save(r.Context(), p)
	if errors.Is(err, settings.ErrInvalid) {
		http.Error(w, "configurações inválidas: confira os limites", http.StatusBadRequest)
		return
	}
	if err != nil {
		databaseFailed(w, "saving the settings", err)
		return
	}
	s.respondAction(w, actionResponse{OK: true, Message: "Configurações salvas", Affected: 1})
}

func (s *server) handleOverview(w http.ResponseWriter, r *http.Request) {
	data, ok := s.adminStore(w)
	if !ok {
		return
	}
	var resp overviewResponse
	var err error
	if resp.Accounts, err = data.CountAccounts(r.Context()); err != nil {
		databaseFailed(w, "counting accounts", err)
		return
	}
	if s.rooms != nil {
		all, err := s.rooms.All(r.Context())
		if err != nil {
			databaseFailed(w, "counting rooms", err)
			return
		}
		resp.Rooms = len(all)
		resp.RoomConnections, resp.DirectPaths = s.roomConns.Stats()
	}
	if !s.legacyCutoff.IsZero() {
		resp.LegacyCutoff = &s.legacyCutoff
	}
	respond(w, resp)
}

// handleSignupLink tells the invite page whether a code still takes signups, without saying
// why one doesn't.
func (s *server) handleSignupLink(w http.ResponseWriter, r *http.Request) {
	if !s.allowCodeAttempt(w, r, &s.guesses.signupCodes) {
		return
	}
	inv, err := s.accounts.SignupLink(r.Context(), r.PathValue("code"))
	if err != nil {
		log.Printf("signup link: %v", err)
		http.Error(w, "não consegui falar com o banco agora; tente de novo em instantes", http.StatusServiceUnavailable)
		return
	}
	if inv == nil {
		s.guesses.signupCodes.fail(s.visitorAddr(r), s.now())
		http.Error(w, "esse convite não vale mais: peça um novo para quem te convidou", http.StatusNotFound)
		return
	}
	respond(w, signupLinkInfo{Label: inv.Label})
}

func randomCode(alphabet string, n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b), nil
}
