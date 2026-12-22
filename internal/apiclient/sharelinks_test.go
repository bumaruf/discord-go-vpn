package apiclient

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestShareLinkCallsReachTheirRoutes(t *testing.T) {
	var calls []string
	opened := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, fmt.Sprintf("%s %s %s", r.Method, r.URL.Path, body))
		switch {
		case r.Method == http.MethodGet && opened:
			fmt.Fprint(w, `{"visit":"v1","sdp":"offer","mac":"m"}`)
		case r.URL.Path == "/v2/links":
			fmt.Fprint(w, `{"id":"l1","expires_at":"2026-12-23T18:00:00Z"}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	c := &Client{Server: srv.URL, Session: "gvs_x"}
	ctx := t.Context()

	link, err := c.CreateShareLink(ctx)
	if err != nil || link.ID != "l1" {
		t.Fatalf("create = %+v, %v", link, err)
	}
	if v, ok, err := c.NextShareVisit(ctx, "l1"); ok || err != nil {
		t.Errorf("next with nobody there = %+v, %v, %v", v, ok, err)
	}
	opened = true
	if v, ok, err := c.NextShareVisit(ctx, "l1"); !ok || err != nil || v.SDP != "offer" {
		t.Errorf("next = %+v, %v, %v", v, ok, err)
	}
	if err := c.AnswerShareVisit(ctx, "l1", "v1", ShareAnswer{Refused: ShareRefusedBusy}); err != nil {
		t.Error(err)
	}
	if err := c.DeleteShareLink(ctx, "l1"); err != nil {
		t.Error(err)
	}
	want := []string{
		"POST /v2/links ",
		"GET /v2/links/l1/offer ",
		"GET /v2/links/l1/offer ",
		`POST /v2/links/l1/visits/v1/answer {"refused":"busy"}`,
		"DELETE /v2/links/l1 ",
	}
	if !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
}
