package roomsupervisor

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/rooms"
)

const serverKey = "bXlzZXJ2ZXJwdWJsaWNrZXl0aGF0aXMzMmJ5dGVzISE="

type fakeAPI struct {
	mu        sync.Mutex
	connects  int
	renews    int
	closed    []string
	connErr   error
	renewErr  error
	networks  apiclient.Networks
	events    chan string
	renewSeen chan struct{}
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{
		networks:  apiclient.Networks{Addresses: []string{"10.20.7.1/32"}, Routes: []string{"10.20.7.0/24"}},
		events:    make(chan string, 4),
		renewSeen: make(chan struct{}, 16),
	}
}

func (f *fakeAPI) Connect(context.Context, apiclient.ConnectRequest) (apiclient.Connection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connects++
	if f.connErr != nil {
		return apiclient.Connection{}, f.connErr
	}
	return apiclient.Connection{ID: "c1", Networks: f.networks, ServerPubKey: serverKey, Endpoint: "203.0.113.1:51822", TTLSeconds: 180}, nil
}

func (f *fakeAPI) Renew(context.Context, apiclient.RenewRequest) (apiclient.Renewal, error) {
	f.mu.Lock()
	f.renews++
	err, n := f.renewErr, f.networks
	f.mu.Unlock()
	f.renewSeen <- struct{}{}
	if err != nil {
		return apiclient.Renewal{}, err
	}
	return apiclient.Renewal{Networks: n, TTLSeconds: 180}, nil
}

func (f *fakeAPI) CloseConnection(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, id)
	return nil
}

func (f *fakeAPI) Events(ctx context.Context, fn func(string, []byte)) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case name := <-f.events:
			fn(name, nil)
		}
	}
}

type fakeIface struct {
	mu      sync.Mutex
	configs []rooms.Config
	closed  bool
	down    chan struct{}
}

func (i *fakeIface) Apply(c rooms.Config) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.configs = append(i.configs, c)
	return nil
}
func (i *fakeIface) Closed() <-chan struct{} { return i.down }
func (i *fakeIface) Close() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.closed = true
}

// harness runs a supervisor whose timers never fire on their own: renewals
// happen only through Refresh and events, and backoffs pass at once.
type harness struct {
	api    *fakeAPI
	ifaces chan *fakeIface
	sup    *Supervisor
	cancel context.CancelFunc
	done   chan error
}

func start(t *testing.T, api *fakeAPI) *harness {
	t.Helper()
	h := &harness{api: api, ifaces: make(chan *fakeIface, 8), done: make(chan error, 1)}
	h.sup = New(Options{API: api, Label: "pc", Open: func() (Interface, error) {
		i := &fakeIface{down: make(chan struct{})}
		h.ifaces <- i
		return i, nil
	}})
	h.sup.after = func(d time.Duration) <-chan time.Time {
		ch := make(chan time.Time, 1)
		// Renewal intervals exceed the backoff cap and never fire.
		if d <= backoffMax {
			ch <- time.Time{}
		}
		return ch
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	go func() { h.done <- h.sup.Run(ctx) }()
	t.Cleanup(cancel)
	return h
}

func (h *harness) waitState(t *testing.T, want State) Status {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case st, ok := <-h.sup.Updates():
			if !ok {
				t.Fatalf("updates closed before state %d", want)
			}
			if st.State == want {
				return st
			}
		case <-deadline:
			t.Fatalf("no state %d; last %+v", want, h.sup.Status())
		}
	}
}

func TestConnectsRenewsOnRoomChangeAndClosesOnStop(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)

	st := h.waitState(t, StateConnected)
	if len(st.Addresses) != 1 || st.Addresses[0].String() != "10.20.7.1/24" {
		t.Fatalf("addresses = %v", st.Addresses)
	}
	iface := <-h.ifaces
	first := iface.configs[0]
	if len(first.Peers) != 1 || first.Peers[0].PublicKey != serverKey || first.Peers[0].AllowedIPs[0].String() != "10.20.7.0/24" {
		t.Fatalf("relay = %+v", first.Peers)
	}

	api.mu.Lock()
	api.networks = apiclient.Networks{Addresses: []string{"10.20.7.1/32", "10.20.9.4/32"}, Routes: []string{"10.20.7.0/24", "10.20.9.0/24"}}
	api.mu.Unlock()
	api.events <- apiclient.EventRooms
	<-api.renewSeen
	deadline := time.After(5 * time.Second)
	for len(h.sup.Status().Addresses) != 2 {
		select {
		case <-deadline:
			t.Fatalf("addresses after the room change = %v", h.sup.Status().Addresses)
		case <-time.After(10 * time.Millisecond):
		}
	}

	h.cancel()
	if err := <-h.done; err != nil {
		t.Fatalf("Run = %v", err)
	}
	if !iface.closed || len(api.closed) != 1 {
		t.Fatalf("iface closed %v, connections closed %v", iface.closed, api.closed)
	}
}

func TestGoneConnectionReconnects(t *testing.T) {
	api := newFakeAPI()
	h := start(t, api)
	h.waitState(t, StateConnected)

	api.mu.Lock()
	api.renewErr = &apiclient.Error{Status: http.StatusGone}
	api.mu.Unlock()
	h.sup.Refresh()
	h.waitState(t, StateRetrying)

	api.mu.Lock()
	api.renewErr = nil
	api.mu.Unlock()
	h.waitState(t, StateConnected)
	api.mu.Lock()
	defer api.mu.Unlock()
	if api.connects != 2 {
		t.Fatalf("connects = %d, want 2", api.connects)
	}
}

func TestRejectedSessionStops(t *testing.T) {
	api := newFakeAPI()
	api.connErr = &apiclient.Error{Status: http.StatusUnauthorized}
	h := start(t, api)
	if err := <-h.done; !errors.Is(err, ErrSignedOut) {
		t.Fatalf("Run = %v, want ErrSignedOut", err)
	}
	if st := h.sup.Status(); st.State != StateSignedOut {
		t.Fatalf("state = %d", st.State)
	}
}

func TestFailedConnectRetries(t *testing.T) {
	api := newFakeAPI()
	api.connErr = errors.New("sem rede")
	h := start(t, api)
	st := h.waitState(t, StateRetrying)
	if st.LastError == nil {
		t.Fatal("retrying without an error")
	}
	api.mu.Lock()
	api.connErr = nil
	api.mu.Unlock()
	h.waitState(t, StateConnected)
}
