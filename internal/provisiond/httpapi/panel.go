package httpapi

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/store"
)

// The panel's lists, as it showed them when it read the database itself.
const (
	invitesLimit   = 100
	devicesLimit   = 500
	inviteLabelMax = 60

	auditDefaultLimit = 100
	auditMaxLimit     = 200
)

// usageCacheTTL matches how often the collector writes daily usage: a fresher answer can't differ.
const usageCacheTTL = 30 * time.Second

const noDatabaseMessage = "sem banco: o servidor não tem dados para o painel"

var (
	isoDay       = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	auditEntryID = regexp.MustCompile(`^[0-9a-f]{24}$`)
)

type inviteJSON struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	// Code is the access key.
	Code        string  `json:"code"`
	MaxSignups  *int    `json:"max_signups"`
	SignupCount int     `json:"signup_count"`
	ExpiresAt   *string `json:"expires_at"`
}

type invitesResponse struct {
	Invites []inviteJSON `json:"invites"`
}

type deviceJSON struct {
	ID          string `json:"id"`
	AccountID   string `json:"account_id"`
	Name        string `json:"name"`
	OSUser      string `json:"os_user,omitempty"`
	AppVersion  string `json:"app_version,omitempty"`
	LastIP      string `json:"last_ip,omitempty"`
	FirstSeenAt string `json:"first_seen_at"`
	LastSeenAt  string `json:"last_seen_at"`
	AccessCount int    `json:"access_count"`
	BlockedAt   string `json:"blocked_at,omitempty"`
}

type devicesResponse struct {
	Devices []deviceJSON `json:"devices"`
	// AccountLabels holds the nicknames of the accounts, or the email of one without, by id.
	AccountLabels map[string]string `json:"account_labels"`
}

type dayUsageJSON struct {
	Day     string `json:"day"`
	RxBytes int64  `json:"rx_bytes"`
	TxBytes int64  `json:"tx_bytes"`
}

type usageResponse struct {
	Days []dayUsageJSON `json:"days"`
}

type accountUsageJSON struct {
	AccountID string `json:"account_id"`
	RxBytes   int64  `json:"rx_bytes"`
	TxBytes   int64  `json:"tx_bytes"`
}

type accountUsageResponse struct {
	Accounts []accountUsageJSON `json:"accounts"`
}

type auditRequest struct {
	ActorID string `json:"actor_id"`
	Action  string `json:"action"`
	Target  string `json:"target"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail"`
}

type auditEntryJSON struct {
	ID      string `json:"id"`
	At      string `json:"at"`
	ActorID string `json:"actor_id"`
	Action  string `json:"action"`
	Target  string `json:"target"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail"`
}

type auditEntriesResponse struct {
	Entries []auditEntryJSON `json:"entries"`
}

type usageCache[T any] struct {
	mu      sync.Mutex
	entries map[string]usageEntry[T]
}

type usageEntry[T any] struct {
	rows    []T
	expires time.Time
}

func (c *usageCache[T]) get(key string, now time.Time) ([]T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	return e.rows, ok && now.Before(e.expires)
}

func (c *usageCache[T]) put(key string, rows []T, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]usageEntry[T])
	}
	for k, e := range c.entries {
		if !now.Before(e.expires) {
			delete(c.entries, k)
		}
	}
	c.entries[key] = usageEntry[T]{rows: rows, expires: now.Add(usageCacheTTL)}
}

func (s *server) panelData(w http.ResponseWriter) (store.PanelData, bool) {
	if s.data == nil {
		http.Error(w, noDatabaseMessage, http.StatusServiceUnavailable)
		return nil, false
	}
	return s.data, true
}

func databaseFailed(w http.ResponseWriter, what string, err error) {
	log.Printf("panel: %s: %v", what, err)
	http.Error(w, "o banco não respondeu", http.StatusServiceUnavailable)
}

func (s *server) handleListInvites(w http.ResponseWriter, r *http.Request) {
	data, ok := s.panelData(w)
	if !ok {
		return
	}
	invites, err := data.ListInvites(r.Context(), invitesLimit)
	if err != nil {
		databaseFailed(w, "listing invites", err)
		return
	}

	resp := invitesResponse{Invites: make([]inviteJSON, len(invites))}
	for i, inv := range invites {
		resp.Invites[i] = inviteJSON{
			ID:          inv.ID,
			Label:       inv.Label,
			Kind:        inv.Kind,
			Status:      inv.Status,
			CreatedAt:   formatTime(inv.CreatedAt),
			Code:        inv.Code,
			MaxSignups:  inv.MaxSignups,
			SignupCount: inv.SignupCount,
		}
		if inv.ExpiresAt != nil {
			t := formatTime(*inv.ExpiresAt)
			resp.Invites[i].ExpiresAt = &t
		}
	}
	respond(w, resp)
}

func (s *server) handleListDevices(w http.ResponseWriter, r *http.Request) {
	data, ok := s.panelData(w)
	if !ok {
		return
	}
	devices, err := data.ListDevices(r.Context(), devicesLimit)
	if err != nil {
		databaseFailed(w, "listing devices", err)
		return
	}
	accountLabels, err := s.accountLabels(r.Context())
	if err != nil {
		databaseFailed(w, "listing account labels", err)
		return
	}

	resp := devicesResponse{Devices: make([]deviceJSON, len(devices)), AccountLabels: accountLabels}
	for i, d := range devices {
		resp.Devices[i] = deviceJSON{
			ID:          d.ID,
			AccountID:   d.AccountID,
			Name:        d.Name,
			OSUser:      d.OSUser,
			AppVersion:  d.AppVersion,
			LastIP:      d.LastIP,
			FirstSeenAt: formatTime(d.CreatedAt),
			LastSeenAt:  formatTime(d.LastSeenAt),
			AccessCount: d.AccessCount,
		}
		if d.BlockedAt != nil {
			resp.Devices[i].BlockedAt = formatTime(*d.BlockedAt)
		}
	}
	respond(w, resp)
}

// firstUsageDay answers 400 itself when the request has no valid one.
func firstUsageDay(w http.ResponseWriter, r *http.Request) (string, bool) {
	from := r.URL.Query().Get("from")
	if !isoDay.MatchString(from) {
		http.Error(w, "from precisa ser uma data AAAA-MM-DD", http.StatusBadRequest)
		return "", false
	}
	return from, true
}

func (s *server) handleUsage(w http.ResponseWriter, r *http.Request) {
	from, ok := firstUsageDay(w, r)
	if !ok {
		return
	}
	device := r.URL.Query().Get("device")
	data, ok := s.panelData(w)
	if !ok {
		return
	}

	key := from + "|" + device
	if days, ok := s.usage.get(key, s.now()); ok {
		respond(w, usageResponse{Days: days})
		return
	}

	rows, err := data.UsageByDay(r.Context(), from, device)
	if err != nil {
		databaseFailed(w, "reading usage", err)
		return
	}
	days := make([]dayUsageJSON, len(rows))
	for i, d := range rows {
		days[i] = dayUsageJSON(d)
	}
	s.usage.put(key, days, s.now())
	respond(w, usageResponse{Days: days})
}

func (s *server) handleAccountUsage(w http.ResponseWriter, r *http.Request) {
	from, ok := firstUsageDay(w, r)
	if !ok {
		return
	}
	data, ok := s.panelData(w)
	if !ok {
		return
	}

	if accounts, ok := s.accountUsage.get(from, s.now()); ok {
		respond(w, accountUsageResponse{Accounts: accounts})
		return
	}

	rows, err := data.UsageByAccount(r.Context(), from)
	if err != nil {
		databaseFailed(w, "reading usage by account", err)
		return
	}
	accounts := make([]accountUsageJSON, len(rows))
	for i, a := range rows {
		accounts[i] = accountUsageJSON(a)
	}
	s.accountUsage.put(from, accounts, s.now())
	respond(w, accountUsageResponse{Accounts: accounts})
}

func (s *server) handleDeleteInvite(w http.ResponseWriter, r *http.Request) {
	data, ok := s.panelData(w)
	if !ok {
		return
	}
	deleted, err := data.DeleteInvite(r.Context(), r.PathValue("id"))
	if err != nil {
		databaseFailed(w, "deleting an invite", err)
		return
	}
	if !deleted {
		http.Error(w, "esse convite não existe", http.StatusNotFound)
		return
	}
	s.respondAction(w, actionResponse{OK: true, Message: "Acesso excluído", Affected: 1})
}

func (s *server) handleAudit(w http.ResponseWriter, r *http.Request) {
	var p auditRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	if p.ActorID == "" || !slices.Contains(store.AuditActions, p.Action) {
		http.Error(w, "registro de auditoria inválido", http.StatusBadRequest)
		return
	}
	data, ok := s.panelData(w)
	if !ok {
		return
	}
	err := data.InsertAudit(r.Context(), store.AuditEntry{
		ActorID: p.ActorID,
		Action:  p.Action,
		Target:  p.Target,
		OK:      p.OK,
		Detail:  p.Detail,
		At:      s.now(),
	})
	if err != nil {
		databaseFailed(w, "recording an audit entry", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	query, err := parseAuditQuery(r.URL.Query())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data, ok := s.panelData(w)
	if !ok {
		return
	}
	entries, err := data.ListAudit(r.Context(), query)
	if err != nil {
		databaseFailed(w, "listing the audit log", err)
		return
	}

	resp := auditEntriesResponse{Entries: make([]auditEntryJSON, len(entries))}
	for i, e := range entries {
		resp.Entries[i] = auditEntryJSON{
			ID:      e.ID,
			At:      formatTime(e.At),
			ActorID: e.ActorID,
			Action:  e.Action,
			Target:  e.Target,
			OK:      e.OK,
			Detail:  e.Detail,
		}
	}
	respond(w, resp)
}

// parseAuditQuery's errors are what the request is answered with.
func parseAuditQuery(values url.Values) (store.AuditQuery, error) {
	// Without a filter, still only the known actions: the log has some that only v1 had.
	query := store.AuditQuery{Limit: auditDefaultLimit, Actions: store.AuditActions, Targets: values["target"]}

	if values.Has("limit") {
		n, err := strconv.Atoi(values.Get("limit"))
		if err != nil || n < 1 || n > auditMaxLimit {
			return store.AuditQuery{}, fmt.Errorf("limit precisa ser de 1 a %d", auditMaxLimit)
		}
		query.Limit = n
	}
	if values.Has("before") {
		query.Before = values.Get("before")
		if !auditEntryID.MatchString(query.Before) {
			return store.AuditQuery{}, errors.New("before precisa ser o id de um registro")
		}
	}
	if actions := values["action"]; len(actions) > 0 {
		for _, action := range actions {
			if !slices.Contains(store.AuditActions, action) {
				return store.AuditQuery{}, errors.New("ação de auditoria desconhecida")
			}
		}
		query.Actions = actions
	}
	return query, nil
}

// accountLabels is empty on a server without accounts.
func (s *server) accountLabels(ctx context.Context) (map[string]string, error) {
	out := map[string]string{}
	if s.admin == nil {
		return out, nil
	}
	accounts, err := s.admin.ListAccounts(ctx, accountsLimit)
	if err != nil {
		return nil, err
	}
	for _, a := range accounts {
		out[a.ID] = cmp.Or(a.Nickname, a.Email)
	}
	return out, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
