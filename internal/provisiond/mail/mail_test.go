package mail

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResendSends(t *testing.T) {
	var got map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"id":"x"}`))
	}))
	defer srv.Close()

	r := Resend{APIKey: "re_key", From: "Go VPN <login@example.com>", URL: srv.URL}
	if err := r.Send(context.Background(), Message{To: "bia@exemplo.com", Subject: "s", HTML: "<p>h</p>", Text: "t"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if auth != "Bearer re_key" || got["from"] != "Go VPN <login@example.com>" || got["subject"] != "s" {
		t.Errorf("request = %q %v", auth, got)
	}
	if to, _ := got["to"].([]any); len(to) != 1 || to[0] != "bia@exemplo.com" {
		t.Errorf("to = %v", got["to"])
	}
}

func TestResendReportsRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"domain not verified"}`, http.StatusForbidden)
	}))
	defer srv.Close()

	err := Resend{APIKey: "k", From: "f", URL: srv.URL}.Send(context.Background(), Message{To: "a@b.co"})
	if err == nil || !strings.Contains(err.Error(), "domain not verified") {
		t.Errorf("Send = %v, want the refusal", err)
	}
}
