package profile

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestAccountSessionLeasesThroughV2(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gvs_ok" {
			http.Error(w, "sem sessão", http.StatusUnauthorized)
			return
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		calls[r.URL.Path] = body
		mu.Unlock()
		if r.URL.Path == "/v2/lease" {
			_, _ = w.Write([]byte(`{"id":"l1","address":"10.9.0.10/32","dns":"1.1.1.1","server_pubkey":"` +
				"yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=" + `","endpoint":"203.0.113.1:51820","ttl_seconds":180}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	src, err := Open("", Provisioning{Server: srv.URL, Session: "gvs_ok", Label: "pc"})
	if err != nil {
		t.Fatal(err)
	}
	src.Close()

	mu.Lock()
	defer mu.Unlock()
	if lease := calls["/v2/lease"]; lease == nil || lease["token"] != "" || lease["label"] != "pc" {
		t.Fatalf("/v2/lease body = %v", lease)
	}
	if rel := calls["/v2/release"]; rel["id"] != "l1" || rel["token"] != "" {
		t.Fatalf("/v2/release body = %v", rel)
	}
}

func TestProvisioningWithASessionIsConfigured(t *testing.T) {
	if !(Provisioning{Server: "https://x", Session: "gvs_1"}).Configured() {
		t.Fatal("session not enough")
	}
	if (Provisioning{Server: "https://x", Token: "t"}).Configured() {
		t.Fatal("token without fingerprint accepted")
	}
}
