//go:build linux

package mobile

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/profile/profiletest"
	"github.com/bumaruf/discord-go-vpn/internal/transport/vpnservice"
)

// fakeHost refuses the interface, so each attempt leases, fails to start the
// transport and releases, which is enough to watch the supervisor run.
type fakeHost struct {
	mu          sync.Mutex
	established []string
	updates     []*Status
	changed     chan struct{}
	refused     chan string
}

func newFakeHost() *fakeHost {
	return &fakeHost{changed: make(chan struct{}, 64), refused: make(chan string, 4)}
}

func (h *fakeHost) Establish(addresses, routes, dns string, mtu int) (int, error) {
	h.mu.Lock()
	h.established = append(h.established, addresses+"|"+routes+"|"+dns)
	h.mu.Unlock()
	return -1, errors.New("permissão negada")
}

func (h *fakeHost) OpenDiscord() {}

func (h *fakeHost) Refused(reason string) { h.refused <- reason }

func (h *fakeHost) Update(s *Status) {
	h.mu.Lock()
	h.updates = append(h.updates, s)
	h.mu.Unlock()
	select {
	case h.changed <- struct{}{}:
	default:
	}
}

// waitFor returns the first update that matches, failing the test after a while.
func (h *fakeHost) waitFor(t *testing.T, match func(*Status) bool) *Status {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		h.mu.Lock()
		for _, s := range h.updates {
			if match(s) {
				h.mu.Unlock()
				return s
			}
		}
		h.mu.Unlock()
		select {
		case <-h.changed:
		case <-deadline:
			t.Fatal("no matching status update")
		}
	}
}

func setup(t *testing.T) {
	t.Helper()
	if err := Init(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Unsetenv("XDG_CONFIG_HOME") })
}

func TestConnectAccountRunsSupervisorOnItsFirstLease(t *testing.T) {
	setup(t)
	p := profiletest.NewProvisiond(t)
	if err := apiclient.SaveSession(apiclient.Session{Server: p.URL, Token: profiletest.Session}); err != nil {
		t.Fatal(err)
	}
	host := newFakeHost()

	s, err := connectAccount("Pixel 8", host)
	if err != nil {
		t.Fatalf("connectAccount: %v", err)
	}
	failed := host.waitFor(t, func(s *Status) bool { return s.State == StateDegraded })
	if failed.LastError == "" || failed.Profile != "acesso do servidor" || !strings.HasPrefix(failed.Server, "127.0.0.1") {
		t.Errorf("degraded status = %+v", failed)
	}
	s.Stop()

	calls := p.Calls("/v2/lease")
	if len(calls) == 0 || calls[0]["label"] != "Pixel 8" {
		t.Errorf("first /v2/lease = %v, want label Pixel 8", calls)
	}
	host.mu.Lock()
	defer host.mu.Unlock()
	if last := host.updates[len(host.updates)-1]; last.State != StateStopped {
		t.Errorf("last update = %+v, want stopped", last)
	}
	if leases, releases := len(calls), len(p.Calls("/v2/release")); leases != releases {
		t.Errorf("%d leases and %d releases: every lease must be released", leases, releases)
	}
}

func TestHostAdapterJoinsLists(t *testing.T) {
	host := newFakeHost()
	_, _ = hostAdapter{host}.Establish(vpnservice.Interface{
		Addresses: []string{"10.9.0.10/32", "fd00::a/128"},
		Routes:    []string{"0.0.0.0/0", "::/0"},
		DNS:       []string{"10.9.0.1"},
		MTU:       1420,
	})
	if len(host.established) != 1 || host.established[0] != "10.9.0.10/32,fd00::a/128|0.0.0.0/0,::/0|10.9.0.1" {
		t.Errorf("established = %v", host.established)
	}
}

func TestConnectFile(t *testing.T) {
	setup(t)
	path := writeConf(t)
	host := newFakeHost()

	s, err := connectFile(path, host)
	if err != nil {
		t.Fatalf("connectFile: %v", err)
	}
	st := host.waitFor(t, func(s *Status) bool { return s.State == StateDegraded })
	s.Stop()
	if st.Profile != "arquivo próprio (casa.conf)" || st.Server != "127.0.0.1" {
		t.Errorf("status = %+v", st)
	}
}

func TestConnectFileReportsBrokenConf(t *testing.T) {
	setup(t)
	if _, err := connectFile(filepath.Join(t.TempDir(), "missing.conf"), newFakeHost()); err == nil {
		t.Error("connectFile succeeded without a file")
	}
}

func TestConnectAccountSaysWhyTheSessionWasRefused(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "esta conta está suspensa", http.StatusUnauthorized)
	}))
	defer srv.Close()
	if err := apiclient.SaveSession(apiclient.Session{Server: srv.URL, Token: "gvs_test"}); err != nil {
		t.Fatal(err)
	}

	_, err := connectAccount("Pixel", newFakeHost())
	if err == nil || err.Error() != "esta conta está suspensa" {
		t.Errorf("err = %v, want the server's reason", err)
	}
	if _, ok := apiclient.LoadSession(); ok {
		t.Error("the refused session is still saved")
	}
}
