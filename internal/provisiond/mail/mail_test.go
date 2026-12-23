package mail

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport/errorreporttest"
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

	r := Resend{APIKey: "re_key", From: "Shade <login@example.com>", URL: srv.URL}
	if err := r.Send(context.Background(), Message{To: "bia@exemplo.com", Subject: "s", HTML: "<p>h</p>", Text: "t"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if auth != "Bearer re_key" || got["from"] != "Shade <login@example.com>" || got["subject"] != "s" {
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

func TestAnEmailThatDoesNotLeaveIsReported(t *testing.T) {
	resend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"bia@exemplo.com refused"}`, http.StatusForbidden)
	}))
	defer resend.Close()
	sentry := errorreporttest.New()
	defer sentry.Close()
	reports := errorreport.New(errorreport.Options{DSN: sentry.DSN(), Release: "abc", Dir: t.TempDir()})
	s := Reported{Sender: Resend{APIKey: "k", From: "f", URL: resend.URL}, Reports: reports}

	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if s.Send(gone, Message{To: "bia@exemplo.com"}) == nil {
		t.Fatal("sent with its request gone")
	}
	reports.Flush(t.Context())
	if n := len(sentry.Received()); n != 0 {
		t.Fatalf("reported a person who gave up waiting (%d events)", n)
	}

	if s.Send(context.Background(), Message{To: "bia@exemplo.com"}) == nil {
		t.Fatal("the refusal was lost")
	}
	reports.Flush(t.Context())
	got := sentry.Received()
	if len(got) != 1 || got[0].Event.Tags["code"] != "login_email" || got[0].Event.Tags["cause"] != "http 403" || strings.Contains(got[0].Raw, "bia@") {
		t.Errorf("received %+v", got)
	}
}
