package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport/errorreporttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
)

// panickingWireGuard fails like a bug in a route would.
type panickingWireGuard struct{ wireguard.Interface }

func (panickingWireGuard) Dump() (map[string]wireguard.PeerStat, error) {
	panic("bia@exemplo.com 203.0.113.9")
}

func TestAPanicInARouteIsReportedAndAnswered(t *testing.T) {
	sentry := errorreporttest.New()
	defer sentry.Close()
	reports := errorreport.New(errorreport.Options{DSN: sentry.DSN(), Release: "abc", Process: "provisiond", Dir: t.TempDir()})
	h := New(Options{WireGuard: panickingWireGuard{}, Reports: reports})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/health", nil))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "bia") {
		t.Errorf("answered %d %q, want a 500 without the reason", rec.Code, rec.Body)
	}
	reports.Flush(t.Context())
	got := sentry.Received()
	if len(got) != 1 {
		t.Fatalf("received %d events, want 1", len(got))
	}
	if e := got[0].Event; e.Tags["code"] != "panic" || e.Tags["step"] != "GET /v2/health" {
		t.Errorf("tags = %v", e.Tags)
	}
	if strings.Contains(got[0].Raw, "bia@") || strings.Contains(got[0].Raw, "203.0.113.9") {
		t.Errorf("the panic's text left:\n%s", got[0].Raw)
	}
}

func TestARouteThatAbortsItsConnectionIsNoPanic(t *testing.T) {
	h := reportPanics(nil, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Error("net/http never got its own signal back")
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

// The step is the route, never the path asked for: that may carry a room's code.
func TestAPanicNamesTheRouteNotThePath(t *testing.T) {
	sentry := errorreporttest.New()
	defer sentry.Close()
	reports := errorreport.New(errorreport.Options{DSN: sentry.DSN(), Release: "abc", Dir: t.TempDir()})
	mux := http.NewServeMux()
	handleGroup(mux, func(next http.Handler) http.Handler { return next }, map[string]http.Handler{
		"GET /v2/rooms/{code}": http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("x") }),
	})
	reportPanics(reports, mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v2/rooms/K7Q-4MX", nil))
	reports.Flush(t.Context())
	got := sentry.Received()
	if len(got) != 1 || strings.Contains(got[0].Raw, "K7Q") || got[0].Event.Tags["step"] != "GET /v2/rooms/{code}" {
		t.Errorf("received %+v", got)
	}
}

func TestThePublicHealthSaysOnlyWhetherItWorks(t *testing.T) {
	ts := newTestServer(t)
	rec := ts.serve(httptest.NewRequest(http.MethodGet, "/v2/health", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"ok":true}` {
		t.Errorf("answered %d %q", rec.Code, rec.Body)
	}
	ts.wg.DumpErr = errors.New("wg0: Permission denied")
	rec = ts.serve(httptest.NewRequest(http.MethodGet, "/v2/health", nil))
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "wg0") {
		t.Errorf("answered %d %q, want a 503 without details", rec.Code, rec.Body)
	}
}
