// Package profiletest provides a fake provisiond for tests of packages that
// acquire leases.
package profiletest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// Session is the account session Provisiond takes; any other gets a 401.
const Session = "gvs_test"

// Provisiond answers /v2/lease, /v2/renew and /v2/release and records every request body by path.
// Set the exported knobs before the first request.
type Provisiond struct {
	URL string

	srv *httptest.Server

	mu       sync.Mutex
	requests map[string][]map[string]string

	LeaseStatus int
	LeaseBody   []byte // served verbatim by /v2/lease with LeaseStatus when set
	RenewStatus int
	TTLSeconds  int

	Renewed  chan struct{}
	Released chan struct{}
}

func NewProvisiond(t testing.TB) *Provisiond {
	t.Helper()
	p := &Provisiond{
		requests:    map[string][]map[string]string{},
		LeaseStatus: http.StatusOK,
		RenewStatus: http.StatusOK,
		TTLSeconds:  180,
		Renewed:     make(chan struct{}, 16),
		Released:    make(chan struct{}, 16),
	}
	p.srv = httptest.NewServer(http.HandlerFunc(p.handle))
	p.URL = p.srv.URL
	t.Cleanup(p.srv.Close)
	return p
}

// Calls returns the request bodies received on path, in order.
func (p *Provisiond) Calls(path string) []map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]map[string]string(nil), p.requests[path]...)
}

// Close makes the server unreachable before the test ends.
func (p *Provisiond) Close() { p.srv.Close() }

// SetRenewStatus changes RenewStatus while requests may be in flight.
func (p *Provisiond) SetRenewStatus(code int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.RenewStatus = code
}

func (p *Provisiond) handle(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+Session {
		http.Error(w, "sessão expirada", http.StatusUnauthorized)
		return
	}
	var body map[string]string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	p.mu.Lock()
	p.requests[r.URL.Path] = append(p.requests[r.URL.Path], body)
	renewStatus := p.RenewStatus
	p.mu.Unlock()

	switch r.URL.Path {
	case "/v2/lease":
		if p.LeaseBody != nil {
			w.WriteHeader(p.LeaseStatus)
			_, _ = w.Write(p.LeaseBody)
			return
		}
		if p.LeaseStatus != http.StatusOK {
			http.Error(w, "sessão expirada", p.LeaseStatus)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":            "lease-1",
			"address":       "10.8.0.7/32",
			"dns":           "10.8.0.1",
			"server_pubkey": "c2VydmVyLXB1YmxpYy1rZXktcGxhY2Vob2xkZXItMzI=",
			"endpoint":      "203.0.113.10:51820",
			"ttl_seconds":   p.TTLSeconds,
		})
	case "/v2/renew":
		w.WriteHeader(renewStatus)
		p.Renewed <- struct{}{}
	case "/v2/release":
		p.Released <- struct{}{}
	default:
		http.NotFound(w, r)
	}
}
