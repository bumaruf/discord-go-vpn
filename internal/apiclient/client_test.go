package apiclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBaseURL(t *testing.T) {
	for in, want := range map[string]string{
		"":                             "https://" + DefaultServer,
		"vpn-api.example.com":          "https://vpn-api.example.com",
		"https://vpn.example.com/":     "https://vpn.example.com",
		"http://127.0.0.1:8080":        "http://127.0.0.1:8080",
		" host.example.com:8443 ":      "https://host.example.com:8443",
		"https://host.example.com/x":   "https://host.example.com/x",
		"HTTPS://Host.Example.com:443": "https://host.example.com",
	} {
		got, err := BaseURL(in)
		if err != nil || got != want {
			t.Errorf("BaseURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := BaseURL("ftp://host"); err == nil {
		t.Error("BaseURL accepted ftp://")
	}
}

func TestErrorsCarryTheServersText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gvs_x" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		http.Error(w, "sessão expirada; entre de novo", http.StatusUnauthorized)
	}))
	defer srv.Close()

	_, err := (&Client{Server: srv.URL, Session: "gvs_x"}).Rooms(context.Background())
	if !IsSignedOut(err) || err.Error() != "sessão expirada; entre de novo" {
		t.Fatalf("err = %v", err)
	}
}

func TestEventsParsesTheStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, ": keepalive\n\nevent: peers\ndata: {\"peers\":[]}\n\nevent: rooms\ndata: {}\n\nevent: end\ndata: {\"reason\":\"reconnect\"}\n\nevent: rooms\ndata: {}\n\n")
	}))
	defer srv.Close()

	var got []string
	err := (&Client{Server: srv.URL, Session: "gvs_x"}).Events(context.Background(), func(name string, data []byte) {
		got = append(got, name+" "+string(data))
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"open ", `peers {"peers":[]}`, "rooms {}", `end {"reason":"reconnect"}`}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
}

func TestEventsOpensOnlyOnAnAcceptedStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "sessão expirada", http.StatusUnauthorized)
	}))
	defer srv.Close()

	opened := false
	err := (&Client{Server: srv.URL, Session: "gvs_x"}).Events(context.Background(), func(name string, _ []byte) {
		opened = opened || name == EventOpen
	})
	if !IsSignedOut(err) || opened {
		t.Fatalf("Events = %v, opened %v; want signed out, never opened", err, opened)
	}
}

func TestIsGone(t *testing.T) {
	if !IsGone(fmt.Errorf("wrapped: %w", &Error{Status: http.StatusGone})) || IsGone(errors.New("x")) {
		t.Fatal("IsGone misreads errors")
	}
}
