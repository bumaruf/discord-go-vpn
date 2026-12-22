// Package signintest is a fake of the server's login routes, for tests of what signs in with
// them.
package signintest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

// Code is the one in every email.
const Code = "482913"

// Server signs in Accounts, and signs up any other email with one of Keys. A wrong code is
// refused, and the third ends the login.
type Server struct {
	*httptest.Server
	Accounts []string
	Keys     []string

	mu     sync.Mutex
	asked  []map[string]any
	logins []*login
}

type login struct {
	email string
	wrong int
	over  bool
}

func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/auth/login", s.login)
	mux.HandleFunc("POST /v2/auth/code", s.code)
	mux.HandleFunc("/", func(http.ResponseWriter, *http.Request) {})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

// Asked is the body of every login asked for, in order.
func (s *Server) Asked() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asked)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, body)
	email, _ := body["email"].(string)
	key, _ := body["access_key"].(string)
	switch {
	case slices.Contains(s.Accounts, email):
	case key == "":
		_ = json.NewEncoder(w).Encode(map[string]any{"access_key_required": true})
		return
	case !slices.Contains(s.Keys, key):
		http.Error(w, "esta chave de acesso não vale", http.StatusGone)
		return
	}
	s.logins = append(s.logins, &login{email: email})
	_ = json.NewEncoder(w).Encode(map[string]any{
		"request_id": string(rune('a' + len(s.logins) - 1)), "poll_secret": "s", "expires_at": "2026-12-11T12:00:00Z",
	})
}

func (s *Server) code(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RequestID string `json:"request_id"`
		Code      string `json:"code"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.logins[body.RequestID[0]-'a']
	switch {
	case l.over:
		http.Error(w, "este pedido de entrada expirou", http.StatusGone)
	case body.Code == Code:
		l.over = true
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "approved", "session_token": "gvs_ok",
			"account": map[string]string{"id": l.email, "email": l.email, "nickname": "bia", "role": "user"},
		})
	default:
		l.wrong++
		if l.over = l.wrong == 3; l.over {
			http.Error(w, "código errado muitas vezes", http.StatusGone)
			return
		}
		http.Error(w, "código errado", http.StatusUnprocessableEntity)
	}
}
