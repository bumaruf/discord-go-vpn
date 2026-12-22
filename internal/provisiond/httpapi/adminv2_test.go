package httpapi

import (
	"context"
	"crypto/rand"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/accesskey"
	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account/accounttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/settings"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/store"
)

// fakeAdmin keeps access keys as invites of the accounts' fake store, so a key created
// here can be signed up with.
type fakeAdmin struct {
	accounts *accounttest.Store
	keys     []store.NewAccessKey
	saved    *settings.Settings
}

func (f *fakeAdmin) InsertAccessKey(_ context.Context, k store.NewAccessKey) error {
	f.keys = append(f.keys, k)
	inv := accounttest.Invite{Key: k.Key, Label: k.Label}
	if k.MaxSignups != nil {
		inv.MaxSignups = *k.MaxSignups
	}
	f.accounts.AddInvite(inv)
	return nil
}

func (f *fakeAdmin) ListAccounts(context.Context, int) ([]account.Account, error) {
	var out []account.Account
	for _, a := range f.accounts.Accounts {
		out = append(out, *a)
	}
	return out, nil
}

func (f *fakeAdmin) CountAccounts(context.Context) (int, error) { return len(f.accounts.Accounts), nil }

func (f *fakeAdmin) SetAccountStatus(_ context.Context, id, status string) (bool, error) {
	a, ok := f.accounts.Accounts[id]
	if ok {
		a.Status = status
	}
	return ok, nil
}

func (f *fakeAdmin) SetAccountRole(_ context.Context, id, role string) (bool, error) {
	a, ok := f.accounts.Accounts[id]
	if ok {
		a.Role = role
	}
	return ok, nil
}

func (f *fakeAdmin) Settings(context.Context) (*settings.Settings, error) { return f.saved, nil }

func (f *fakeAdmin) SaveSettings(_ context.Context, s settings.Settings) error {
	f.saved = &s
	return nil
}

func newAdminServer(t *testing.T) (*accountServer, *fakeAdmin) {
	t.Helper()
	as := newAccountServer(t)
	as.config.PanelSecret = panelTestSecret
	admin := &fakeAdmin{accounts: as.store}
	as.admin = admin
	as.settings = settings.New(admin, as.clock.now)
	as.withRooms()
	return as, admin
}

func TestAccessKeys(t *testing.T) {
	as, admin := newAdminServer(t)
	expires := as.clock.now().Add(48 * time.Hour).Format(time.RFC3339)

	rec := as.serve(panelRequest(t, http.MethodPost, "/admin/access-keys", createAccessKeyRequest{Label: "Galera do Valheim", Kind: store.InviteGlobal, ExpiresAt: &expires, CreatedBy: "admin"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create = %d %q", rec.Code, rec.Body.String())
	}
	key := decodeBody[accessKeyResponse](t, rec)
	if key.Key != admin.keys[0].Key || !strings.HasPrefix(key.Key, accesskey.Prefix) || admin.keys[0].ExpiresAt == nil || admin.keys[0].MaxSignups != nil {
		t.Errorf("key = %+v, stored %+v", key, admin.keys[0])
	}

	rec = as.serve(panelRequest(t, http.MethodPost, "/admin/access-keys", createAccessKeyRequest{Label: "Bia", Kind: store.InviteIndividual, CreatedBy: "admin"}))
	if rec.Code != http.StatusOK || *admin.keys[1].MaxSignups != 1 {
		t.Errorf("an individual key = %d, max %v", rec.Code, admin.keys[1].MaxSignups)
	}

	past := as.clock.now().Add(-time.Hour).Format(time.RFC3339)
	if rec := as.serve(panelRequest(t, http.MethodPost, "/admin/access-keys", createAccessKeyRequest{Label: "x", Kind: store.InviteGlobal, ExpiresAt: &past, CreatedBy: "admin"})); rec.Code != http.StatusBadRequest {
		t.Errorf("an expired key = %d, want 400", rec.Code)
	}

	rec = as.post(t, "/v2/auth/login", loginRequest{Email: "bia@exemplo.com", AccessKey: strings.ToLower(key.Key), TypedCode: true})
	if rec.Code != http.StatusOK || decodeBody[loginResponse](t, rec).RequestID == "" {
		t.Errorf("signing up with the key = %d %q", rec.Code, rec.Body.String())
	}
}

func TestAdminAccounts(t *testing.T) {
	as, _ := newAdminServer(t)
	bia := as.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	token := as.sessionFor(t, "bia@exemplo.com")
	if rec := as.serve(as.authed(t, http.MethodPost, "/v2/lease", token, accountLeaseRequest{PubKey: testPublicKey(3), Label: "pc"})); rec.Code != http.StatusOK {
		t.Fatalf("lease = %d %q", rec.Code, rec.Body.String())
	}

	rec := as.serve(panelRequest(t, http.MethodGet, "/admin/accounts", nil))
	list := decodeBody[adminAccountsResponse](t, rec)
	if len(list.Accounts) != 1 || list.Accounts[0].Email != "bia@exemplo.com" || list.Accounts[0].Role != account.RoleUser {
		t.Errorf("accounts = %+v", list)
	}

	rec = as.serve(panelRequest(t, http.MethodPost, "/admin/accounts/"+bia.ID+"/suspend", nil))
	if res := decodeBody[actionResponse](t, rec); rec.Code != http.StatusOK || res.Affected != 1 {
		t.Errorf("suspend = %d %+v", rec.Code, res)
	}
	if len(as.registry.Leases()) != 0 {
		t.Error("the suspended account's tunnel stayed up")
	}
	if rec := as.serve(as.authed(t, http.MethodGet, "/v2/me", token, nil)); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "suspensa") {
		t.Errorf("a suspended session = %d %q, want 401 saying the account is suspended", rec.Code, rec.Body.String())
	}
	as.serve(panelRequest(t, http.MethodPost, "/admin/accounts/"+bia.ID+"/activate", nil))
	if rec := as.serve(as.authed(t, http.MethodGet, "/v2/me", token, nil)); rec.Code != http.StatusOK {
		t.Errorf("a reactivated session = %d", rec.Code)
	}

	if rec := as.serve(panelRequest(t, http.MethodPut, "/admin/accounts/"+bia.ID+"/role", roleRequest{Role: "root"})); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown role = %d", rec.Code)
	}
	as.serve(panelRequest(t, http.MethodPut, "/admin/accounts/"+bia.ID+"/role", roleRequest{Role: account.RoleAdmin}))
	if me := decode[accountJSON](t, as.serve(as.authed(t, http.MethodGet, "/v2/me", token, nil)).Body.Bytes()); me.Role != account.RoleAdmin {
		t.Errorf("role after the change = %q", me.Role)
	}
	if rec := as.serve(panelRequest(t, http.MethodPost, "/admin/accounts/nobody/suspend", nil)); rec.Code != http.StatusNotFound {
		t.Errorf("unknown account = %d", rec.Code)
	}
}

func TestAdminRoomsSettingsOverview(t *testing.T) {
	as, _ := newAdminServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	token := as.sessionFor(t, "bia@exemplo.com")

	next := settings.Defaults()
	next.RoomCreation = settings.RoomCreationAdmins
	if rec := as.serve(panelRequest(t, http.MethodPut, "/admin/settings", next)); rec.Code != http.StatusOK {
		t.Fatalf("save settings = %d %q", rec.Code, rec.Body.String())
	}
	if got := decodeBody[settings.Settings](t, as.serve(panelRequest(t, http.MethodGet, "/admin/settings", nil))); got != next {
		t.Errorf("settings = %+v", got)
	}
	if rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms", token, createRoomRequest{Name: "Sexta"})); rec.Code != http.StatusForbidden {
		t.Errorf("a user creating a room with admins-only = %d", rec.Code)
	}
	bad := next
	bad.RoomsPerAccount = 0
	if rec := as.serve(panelRequest(t, http.MethodPut, "/admin/settings", bad)); rec.Code != http.StatusBadRequest {
		t.Errorf("invalid settings = %d", rec.Code)
	}
	next.RoomCreation = settings.RoomCreationEveryone
	as.serve(panelRequest(t, http.MethodPut, "/admin/settings", next))

	room := decode[roomJSON](t, as.serve(as.authed(t, http.MethodPost, "/v2/rooms", token, createRoomRequest{Name: "Sexta"})).Body.Bytes())
	list := decodeBody[roomsResponse](t, as.serve(panelRequest(t, http.MethodGet, "/admin/rooms", nil)))
	if len(list.Rooms) != 1 || list.Rooms[0].Members[0].Nickname != "bia" {
		t.Errorf("admin rooms = %+v", list)
	}
	rec := as.serve(panelRequest(t, http.MethodGet, "/admin/overview", nil))
	if !strings.Contains(rec.Body.String(), `"legacy_cutoff":null`) {
		t.Errorf("overview = %s, want legacy_cutoff null without a cutoff", rec.Body.String())
	}
	overview := decodeBody[overviewResponse](t, rec)
	if overview.Accounts != 1 || overview.Rooms != 1 || overview.LegacyCutoff != nil {
		t.Errorf("overview = %+v, want no v1 cutoff", overview)
	}
	as.legacyCutoff = time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	overview = decodeBody[overviewResponse](t, as.serve(panelRequest(t, http.MethodGet, "/admin/overview", nil)))
	if overview.LegacyCutoff == nil || !overview.LegacyCutoff.Equal(as.legacyCutoff) {
		t.Errorf("overview cutoff = %v, want %v", overview.LegacyCutoff, as.legacyCutoff)
	}
	if rec := as.serve(panelRequest(t, http.MethodDelete, "/admin/rooms/"+room.ID, nil)); rec.Code != http.StatusOK {
		t.Errorf("delete room = %d", rec.Code)
	}
	if list := decodeBody[roomsResponse](t, as.serve(panelRequest(t, http.MethodGet, "/admin/rooms", nil))); len(list.Rooms) != 0 {
		t.Errorf("rooms after delete = %+v", list)
	}
	if rec := as.serve(panelRequest(t, http.MethodDelete, "/admin/rooms/"+room.ID, nil)); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "não existe mais") {
		t.Errorf("deleting it again = %d %q, want 404 saying it is gone", rec.Code, rec.Body.String())
	}
}

func TestAdminV2RoutesNeedTheSecret(t *testing.T) {
	as, _ := newAdminServer(t)
	for _, path := range []string{"/admin/accounts", "/admin/rooms", "/admin/settings", "/admin/overview"} {
		req := panelRequest(t, http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer wrong")
		if rec := as.serve(req); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s with a wrong secret = %d", path, rec.Code)
		}
	}
}

func TestAdminV2ContractFixtures(t *testing.T) {
	t.Run("access key request", func(t *testing.T) {
		contracttest.AssertRoundTrip[createAccessKeyRequest](t, "admin-access-key-request.json")
	})
	t.Run("access key response", func(t *testing.T) {
		contracttest.AssertRoundTrip[accessKeyResponse](t, "admin-access-key-response.json")
	})
	t.Run("accounts", func(t *testing.T) { contracttest.AssertRoundTrip[adminAccountsResponse](t, "admin-accounts.json") })
	t.Run("settings", func(t *testing.T) { contracttest.AssertRoundTrip[settings.Settings](t, "admin-settings.json") })
	t.Run("overview", func(t *testing.T) { contracttest.AssertRoundTrip[overviewResponse](t, "admin-overview.json") })
}

// ADMIN_EMAILS keeps its accounts admins whatever role is stored, so demoting one would only
// pretend to work.
func TestDemotingAnAdminFromTheEnvironmentIsRefused(t *testing.T) {
	as, _ := newAdminServer(t)
	as.accounts = account.New(account.Options{
		Store: as.store, Mail: as.outbox, Now: as.clock.now, Random: rand.Reader,
		AppURL: "https://vpn.example.com", AdminEmails: []string{"otavio@exemplo.com"},
	})
	otavio := as.store.AddAccount(account.Account{Email: "otavio@exemplo.com"})
	bia := as.store.AddAccount(account.Account{Email: "bia@exemplo.com", Role: account.RoleAdmin})

	rec := as.serve(panelRequest(t, http.MethodPut, "/admin/accounts/"+otavio.ID+"/role", roleRequest{Role: account.RoleUser}))
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ADMIN_EMAILS") {
		t.Errorf("demoting an ADMIN_EMAILS account = %d %q, want 409 naming ADMIN_EMAILS", rec.Code, rec.Body.String())
	}
	if rec := as.serve(panelRequest(t, http.MethodPut, "/admin/accounts/"+bia.ID+"/role", roleRequest{Role: account.RoleUser})); rec.Code != http.StatusOK {
		t.Errorf("demoting a stored admin = %d %q", rec.Code, rec.Body.String())
	}
}
