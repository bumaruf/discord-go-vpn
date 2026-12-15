package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transfer"
)

// fakeService answers the control connection with a hello and, unless rooms is nil, the
// rooms status it replays.
func fakeService(t *testing.T, rooms *control.RoomsStatus) {
	t.Helper()
	dialService = func() (*control.Conn, error) {
		ours, theirs := net.Pipe()
		go func() {
			c := control.NewConn(theirs)
			_ = c.Send(control.Event{Hello: &control.Hello{Version: "test"}})
			if rooms != nil {
				_ = c.Send(control.Event{Rooms: rooms})
			}
			for {
				var req control.Request
				if c.Receive(&req) != nil {
					return
				}
			}
		}()
		return control.NewConn(ours), nil
	}
	t.Cleanup(func() { dialService = control.Dial })
}

// fakeTransfers is /v2/transfers, recording each request's path and close outcome. Every
// answer is a claimed transfer, but a read after the claim answers ended, when set.
type fakeTransfers struct {
	mu       sync.Mutex
	paths    []string
	outcomes []string
	ended    string
}

func (f *fakeTransfers) start(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.paths = append(f.paths, r.URL.Path)
		if strings.HasSuffix(r.URL.Path, "/close") {
			var body struct{ Outcome string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.outcomes = append(f.outcomes, body.Outcome)
		}
		state := apiclient.TransferClaimed
		if f.ended != "" && r.Method == http.MethodGet && r.URL.Path == "/v2/transfers/t1" {
			state = f.ended
		}
		_ = json.NewEncoder(w).Encode(apiclient.Transfer{ID: "t1", State: state, PeerNickname: "ana", Files: 2, Bytes: 2048})
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	if err := apiclient.SaveSession(apiclient.Session{Server: srv.URL, Token: "gvs_test"}); err != nil {
		t.Fatal(err)
	}
}

func (f *fakeTransfers) seen() ([]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.paths...), append([]string(nil), f.outcomes...)
}

// A transfer only goes over a room network that is already up: it never turns it on.
func TestTransfersRefuseWhileTheRoomNetworkIsOff(t *testing.T) {
	for name, rooms := range map[string]*control.RoomsStatus{
		"never up":   nil,
		"connecting": {State: roomsupervisor.StateConnecting},
	} {
		api := &fakeTransfers{}
		api.start(t)
		fakeService(t, rooms)
		file := filepath.Join(t.TempDir(), "a.txt")
		if err := os.WriteFile(file, []byte("um"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := runSend([]string{file}); code != 1 {
			t.Errorf("%s: send = %d, want 1", name, code)
		}
		if code := runReceive([]string{"1234"}); code != 1 {
			t.Errorf("%s: receive = %d, want 1", name, code)
		}
		if paths, _ := api.seen(); len(paths) != 0 {
			t.Errorf("%s: asked the server %q with the room network off", name, paths)
		}
	}
}

func TestReceiveDeclinedSavesNothingAndTellsTheServer(t *testing.T) {
	api := &fakeTransfers{}
	api.start(t)
	fakeService(t, &control.RoomsStatus{State: roomsupervisor.StateConnected})
	stdin = strings.NewReader("n\n")
	t.Cleanup(func() { stdin = os.Stdin })
	dir := filepath.Join(t.TempDir(), "Shade")

	if code := runReceive([]string{"-dir", dir, "1234"}); code != 0 {
		t.Fatalf("receive = %d", code)
	}
	paths, outcomes := api.seen()
	// The reads of the watch over the offer while the person decides change nothing.
	paths = slices.DeleteFunc(paths, func(p string) bool { return p == "/v2/events" || p == "/v2/transfers/t1" })
	if len(paths) != 2 || paths[0] != "/v2/transfers/claim" || paths[1] != "/v2/transfers/t1/close" {
		t.Errorf("server got %q, want the claim and the close", paths)
	}
	if len(outcomes) != 1 || outcomes[0] != apiclient.TransferCancelled {
		t.Errorf("closed as %q, want cancelled", outcomes)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the folder was made for a declined offer: %v", err)
	}
}

func TestValidForReadsTheServersExpiry(t *testing.T) {
	now := time.Date(2026, 12, 14, 3, 0, 0, 0, time.UTC)
	for expires, want := range map[string]string{
		now.Add(10 * time.Minute).Format(time.RFC3339): "; vale por 10 minutos",
		now.Add(30 * time.Second).Format(time.RFC3339): "; vale por 1 minuto",
		now.Add(-time.Minute).Format(time.RFC3339):     "",
		"": "",
	} {
		if got := validFor(expires, now); got != want {
			t.Errorf("validFor(%q) = %q, want %q", expires, got, want)
		}
	}
}

// An offer the sender cancels while the person reads the question ends the wait at once.
func TestReceiveStopsAskingOnceTheOfferEnds(t *testing.T) {
	api := &fakeTransfers{ended: apiclient.TransferCancelled}
	api.start(t)
	fakeService(t, &control.RoomsStatus{State: roomsupervisor.StateConnected})
	unanswered, _ := io.Pipe()
	stdin = unanswered
	t.Cleanup(func() { stdin = os.Stdin })

	code := make(chan int, 1)
	go func() { code <- runReceive([]string{"-dir", t.TempDir(), "1234"}) }()
	select {
	case c := <-code:
		if c != 1 {
			t.Errorf("receive = %d, want 1", c)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("receive kept asking about an offer that ended")
	}
	if _, outcomes := api.seen(); len(outcomes) != 0 {
		t.Errorf("closed an offer the server already ended: %q", outcomes)
	}
}

func TestProgressNamesEachFile(t *testing.T) {
	var out bytes.Buffer
	show := progressPrinter(&out)
	show(transfer.Progress{Path: "fotos/a.jpg", File: 1, Files: 2, FileSize: 10, FileDone: 10, Done: 10, Total: 30})
	show(transfer.Progress{Path: "fotos/b.jpg", File: 2, Files: 2, FileSize: 20, FileDone: 5, Done: 15, Total: 30})
	show(transfer.Progress{Path: "fotos/b.jpg", File: 2, Files: 2, FileSize: 20, FileDone: 20, Done: 30, Total: 30})
	got := out.String()
	for _, want := range []string{"[1/2] fotos/a.jpg", "[2/2] fotos/b.jpg", "100%"} {
		if !strings.Contains(got, want) {
			t.Errorf("progress lacks %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "fotos/b.jpg") != 1 {
		t.Errorf("a file is named more than once:\n%s", got)
	}
}
