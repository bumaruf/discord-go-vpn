package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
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
	err        error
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
	{http.MethodPost, "/admin/audit"},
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
