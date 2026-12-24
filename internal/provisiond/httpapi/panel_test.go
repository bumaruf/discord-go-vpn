package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/store"
)

const panelTestSecret = "panel-secret-for-tests"

// fakePanelData answers the panel's queries from its fields and records its writes.
type fakePanelData struct {
	invites    []store.InviteSummary
	devices    []store.DeviceSummary
	usage      []store.DayUsage
	usageCalls []string // "from|identity" of each UsageByDay call
	missing    bool     // DeleteInvite finds no invite
	audits     []store.AuditEntry

	accountUsage      []store.AccountUsage
	accountUsageCalls []string // the first day of each UsageByAccount call
	auditQueries      []store.AuditQuery

	err error
}

func (f *fakePanelData) ListInvites(context.Context, int) ([]store.InviteSummary, error) {
	return f.invites, f.err
}

func (f *fakePanelData) ListDevices(context.Context, int) ([]store.DeviceSummary, error) {
	return f.devices, f.err
}

func (f *fakePanelData) UsageByDay(_ context.Context, from, identity string) ([]store.DayUsage, error) {
	f.usageCalls = append(f.usageCalls, from+"|"+identity)
	return f.usage, f.err
}

func (f *fakePanelData) UsageByAccount(_ context.Context, from string) ([]store.AccountUsage, error) {
	f.accountUsageCalls = append(f.accountUsageCalls, from)
	return f.accountUsage, f.err
}

func (f *fakePanelData) ListAudit(_ context.Context, q store.AuditQuery) ([]store.AuditEntry, error) {
	f.auditQueries = append(f.auditQueries, q)
	return f.audits, f.err
}

func (f *fakePanelData) DeleteInvite(context.Context, string) (bool, error) {
	return !f.missing, f.err
}

func (f *fakePanelData) InsertAudit(_ context.Context, e store.AuditEntry) error {
	f.audits = append(f.audits, e)
	return f.err
}

func newPanelTestServer(t *testing.T) (*testServer, *fakePanelData) {
	t.Helper()
	ts := newTestServer(t)
	ts.config.PanelSecret = panelTestSecret
	data := &fakePanelData{}
	ts.data = data
	return ts, data
}

func panelRequest(t *testing.T, method, path string, body any) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Authorization", "Bearer "+panelTestSecret)
	return req
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body.String(), err)
	}
	return v
}

var panelDataRoutes = []struct{ method, path string }{
	{http.MethodGet, "/admin/invites"},
	{http.MethodDelete, "/admin/invites/" + testInviteID},
	{http.MethodGet, "/admin/devices"},
	{http.MethodGet, "/admin/usage?from=2026-09-01"},
	{http.MethodGet, "/admin/usage/accounts?from=2026-09-01"},
	{http.MethodPost, "/admin/audit"},
	{http.MethodGet, "/admin/audit"},
}

func TestPanelDataRoutesRequireThePanelSecret(t *testing.T) {
	for _, route := range panelDataRoutes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			t.Run("404 without the secret configured", func(t *testing.T) {
				ts := newTestServer(t)
				assertStatus(t, ts.serve(adminRequest(route.method, route.path, panelTestSecret)), http.StatusNotFound)
			})
			t.Run("401 with a wrong bearer", func(t *testing.T) {
				ts, _ := newPanelTestServer(t)
				assertStatus(t, ts.serve(adminRequest(route.method, route.path, "wrong-secret")), http.StatusUnauthorized)
			})
		})
	}
}

func TestPanelDataRoutesWithoutDatabase(t *testing.T) {
	bodies := map[string]any{
		"POST /admin/audit": auditRequest{ActorID: "admin", Action: "revoke_invite"},
	}
	for _, route := range panelDataRoutes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			ts, _ := newPanelTestServer(t)
			ts.data = nil
			body := bodies[route.method+" "+route.path]
			assertStatus(t, ts.serve(panelRequest(t, route.method, route.path, body)), http.StatusServiceUnavailable)
		})
	}
}

func TestListInvites(t *testing.T) {
	ts, data := newPanelTestServer(t)
	eight := 8
	data.invites = []store.InviteSummary{{
		ID: testInviteID, Label: "Galera do Valheim", Kind: store.InviteGlobal, Code: testKey, Status: store.InviteActive,
		CreatedAt: time.Date(2026, 9, 12, 9, 0, 0, 0, time.FixedZone("BRT", -3*3600)), MaxSignups: &eight, SignupCount: 4,
	}}

	rec := ts.serve(panelRequest(t, http.MethodGet, "/admin/invites", nil))
	assertStatus(t, rec, http.StatusOK)

	want := invitesResponse{Invites: []inviteJSON{{
		ID: testInviteID, Label: "Galera do Valheim", Kind: store.InviteGlobal, Code: testKey, Status: store.InviteActive,
		CreatedAt: "2026-09-12T12:00:00Z", MaxSignups: &eight, SignupCount: 4,
	}}}
	if got := decodeBody[invitesResponse](t, rec); !reflect.DeepEqual(got, want) {
		t.Errorf("invites = %+v, want %+v", got, want)
	}
}

func TestDevicesCarryTheirAppVersion(t *testing.T) {
	ts, data := newPanelTestServer(t)
	data.devices = []store.DeviceSummary{{ID: "new", AppVersion: "v2.1.0"}, {ID: "old"}}

	rec := ts.serve(panelRequest(t, http.MethodGet, "/admin/devices", nil))
	assertStatus(t, rec, http.StatusOK)

	devices := decodeBody[struct{ Devices []map[string]any }](t, rec).Devices
	if len(devices) != 2 || devices[0]["app_version"] != "v2.1.0" {
		t.Fatalf("devices = %v, want the first with app_version v2.1.0", devices)
	}
	if version, present := devices[1]["app_version"]; present {
		t.Errorf("a device without a version answers app_version %q, want it omitted", version)
	}
}

func TestDeleteInvite(t *testing.T) {
	ts, data := newPanelTestServer(t)
	remove := func() *httptest.ResponseRecorder {
		return ts.serve(panelRequest(t, http.MethodDelete, "/admin/invites/"+testInviteID, nil))
	}
	assertStatus(t, remove(), http.StatusOK)
	data.missing = true
	assertStatus(t, remove(), http.StatusNotFound)
}

func TestDatabaseFailureAnswers503(t *testing.T) {
	ts, data := newPanelTestServer(t)
	captureLog(t)
	data.err = errors.New("server selection error")

	assertStatus(t, ts.serve(panelRequest(t, http.MethodGet, "/admin/devices", nil)), http.StatusServiceUnavailable)
}

func TestUsage(t *testing.T) {
	t.Run("rejects a malformed day", func(t *testing.T) {
		ts, _ := newPanelTestServer(t)
		assertStatus(t, ts.serve(panelRequest(t, http.MethodGet, "/admin/usage?from=ontem", nil)), http.StatusBadRequest)
	})

	t.Run("reads one device's usage", func(t *testing.T) {
		ts, data := newPanelTestServer(t)
		data.usage = []store.DayUsage{{Day: "2026-09-12", RxBytes: 10, TxBytes: 20}}

		rec := ts.serve(panelRequest(t, http.MethodGet, "/admin/usage?from=2026-09-01&device=dev1", nil))
		assertStatus(t, rec, http.StatusOK)

		got := decodeBody[usageResponse](t, rec)
		if len(got.Days) != 1 || got.Days[0] != (dayUsageJSON{Day: "2026-09-12", RxBytes: 10, TxBytes: 20}) {
			t.Errorf("days = %+v", got.Days)
		}
		if len(data.usageCalls) != 1 || data.usageCalls[0] != "2026-09-01|dev1" {
			t.Errorf("queries = %v", data.usageCalls)
		}
	})

	t.Run("answers from the cache until the collector could have written again", func(t *testing.T) {
		ts, data := newPanelTestServer(t)
		get := func() {
			assertStatus(t, ts.serve(panelRequest(t, http.MethodGet, "/admin/usage?from=2026-09-01", nil)), http.StatusOK)
		}

		get()
		ts.clock.advance(usageCacheTTL - time.Second)
		get()
		if len(data.usageCalls) != 1 {
			t.Fatalf("queries within the TTL = %d, want 1", len(data.usageCalls))
		}

		ts.clock.advance(time.Second)
		get()
		if len(data.usageCalls) != 2 {
			t.Errorf("queries after the TTL = %d, want 2", len(data.usageCalls))
		}
	})
}

func TestAudit(t *testing.T) {
	t.Run("stores the entry as of now", func(t *testing.T) {
		ts, data := newPanelTestServer(t)
		entry := auditRequest{ActorID: "admin", Action: "revoke_invite", Target: testInviteID, OK: true, Detail: "Convite revogado"}

		assertStatus(t, ts.serve(panelRequest(t, http.MethodPost, "/admin/audit", entry)), http.StatusNoContent)

		want := store.AuditEntry{ActorID: "admin", Action: "revoke_invite", Target: testInviteID, OK: true, Detail: "Convite revogado", At: ts.now()}
		if len(data.audits) != 1 || data.audits[0] != want {
			t.Errorf("audits = %+v, want [%+v]", data.audits, want)
		}
	})

	t.Run("400 for an unknown action", func(t *testing.T) {
		ts, data := newPanelTestServer(t)
		entry := auditRequest{ActorID: "admin", Action: "drop_database"}
		assertStatus(t, ts.serve(panelRequest(t, http.MethodPost, "/admin/audit", entry)), http.StatusBadRequest)
		if len(data.audits) != 0 {
			t.Error("an unknown action was stored")
		}
	})
}

func TestAccountUsage(t *testing.T) {
	t.Run("rejects a missing or malformed day", func(t *testing.T) {
		for _, query := range []string{"", "?from=ontem"} {
			ts, _ := newPanelTestServer(t)
			assertStatus(t, ts.serve(panelRequest(t, http.MethodGet, "/admin/usage/accounts"+query, nil)), http.StatusBadRequest)
		}
	})

	t.Run("answers each account's usage in the store's order", func(t *testing.T) {
		ts, data := newPanelTestServer(t)
		data.accountUsage = []store.AccountUsage{
			{AccountID: "big", RxBytes: 10, TxBytes: 200},
			{AccountID: "small", RxBytes: 7, TxBytes: 1},
		}

		rec := ts.serve(panelRequest(t, http.MethodGet, "/admin/usage/accounts?from=2026-09-01", nil))
		assertStatus(t, rec, http.StatusOK)

		want := accountUsageResponse{Accounts: []accountUsageJSON{
			{AccountID: "big", RxBytes: 10, TxBytes: 200},
			{AccountID: "small", RxBytes: 7, TxBytes: 1},
		}}
		if got := decodeBody[accountUsageResponse](t, rec); !reflect.DeepEqual(got, want) {
			t.Errorf("accounts = %+v, want %+v", got, want)
		}
	})

	t.Run("caches each first day for as long as the server's usage", func(t *testing.T) {
		ts, data := newPanelTestServer(t)
		get := func(from string) {
			assertStatus(t, ts.serve(panelRequest(t, http.MethodGet, "/admin/usage/accounts?from="+from, nil)), http.StatusOK)
		}

		get("2026-09-01")
		ts.clock.advance(usageCacheTTL - time.Second)
		get("2026-09-01")
		get("2026-09-02")
		ts.clock.advance(time.Second)
		get("2026-09-01")
		if want := []string{"2026-09-01", "2026-09-02", "2026-09-01"}; !reflect.DeepEqual(data.accountUsageCalls, want) {
			t.Errorf("queries = %v, want %v", data.accountUsageCalls, want)
		}
	})

	t.Run("503 when the database fails, which isn't cached", func(t *testing.T) {
		ts, data := newPanelTestServer(t)
		captureLog(t)
		get := func() *httptest.ResponseRecorder {
			return ts.serve(panelRequest(t, http.MethodGet, "/admin/usage/accounts?from=2026-09-01", nil))
		}
		data.err = errors.New("server selection error")
		assertStatus(t, get(), http.StatusServiceUnavailable)
		data.err = nil
		assertStatus(t, get(), http.StatusOK)
	})
}

func TestListAudit(t *testing.T) {
	const entryID = "65f1a2b3c4d5e6f7a8b9c0f1"

	t.Run("answers the entries", func(t *testing.T) {
		ts, data := newPanelTestServer(t)
		data.audits = []store.AuditEntry{{
			ID: entryID, ActorID: "admin", Action: "revoke_invite", Target: testInviteID, OK: true, Detail: "Convite revogado",
			At: time.Date(2026, 9, 12, 9, 0, 0, 0, time.FixedZone("BRT", -3*3600)),
		}}

		rec := ts.serve(panelRequest(t, http.MethodGet, "/admin/audit", nil))
		assertStatus(t, rec, http.StatusOK)

		want := auditEntriesResponse{Entries: []auditEntryJSON{{
			ID: entryID, At: "2026-09-12T12:00:00Z", ActorID: "admin", Action: "revoke_invite", Target: testInviteID, OK: true, Detail: "Convite revogado",
		}}}
		if got := decodeBody[auditEntriesResponse](t, rec); !reflect.DeepEqual(got, want) {
			t.Errorf("entries = %+v, want %+v", got, want)
		}
	})

	t.Run("an empty log is an empty list", func(t *testing.T) {
		ts, _ := newPanelTestServer(t)
		rec := ts.serve(panelRequest(t, http.MethodGet, "/admin/audit", nil))
		if got := strings.TrimSpace(rec.Body.String()); got != `{"entries":[]}` {
			t.Errorf("body = %s", got)
		}
	})

	t.Run("asks for what the query says", func(t *testing.T) {
		cases := []struct {
			query string
			want  store.AuditQuery
		}{
			{"", store.AuditQuery{Limit: 100, Actions: store.AuditActions}},
			{"?limit=1", store.AuditQuery{Limit: 1, Actions: store.AuditActions}},
			{"?limit=200&before=" + entryID, store.AuditQuery{Limit: 200, Before: entryID, Actions: store.AuditActions}},
			{"?action=block_device&action=unblock_device&target=dev1&target=dev2", store.AuditQuery{
				Limit: 100, Actions: []string{"block_device", "unblock_device"}, Targets: []string{"dev1", "dev2"},
			}},
		}
		for _, c := range cases {
			ts, data := newPanelTestServer(t)
			assertStatus(t, ts.serve(panelRequest(t, http.MethodGet, "/admin/audit"+c.query, nil)), http.StatusOK)
			if len(data.auditQueries) != 1 || !reflect.DeepEqual(data.auditQueries[0], c.want) {
				t.Errorf("%q asked for %+v, want %+v", c.query, data.auditQueries, c.want)
			}
		}
	})

	t.Run("503 when the database fails, not an empty log", func(t *testing.T) {
		ts, data := newPanelTestServer(t)
		captureLog(t)
		data.err = errors.New("server selection error")
		assertStatus(t, ts.serve(panelRequest(t, http.MethodGet, "/admin/audit", nil)), http.StatusServiceUnavailable)
	})

	t.Run("400 for a malformed query", func(t *testing.T) {
		for _, query := range []string{
			"limit=0", "limit=201", "limit=-1", "limit=dez", "limit=",
			"before=ontem", "before=", "before=" + entryID + "0",
			"action=drop_database", "action=block_device&action=drop_database",
		} {
			ts, data := newPanelTestServer(t)
			assertStatus(t, ts.serve(panelRequest(t, http.MethodGet, "/admin/audit?"+query, nil)), http.StatusBadRequest)
			if len(data.auditQueries) != 0 {
				t.Errorf("%q reached the database", query)
			}
		}
	})
}
