//go:build e2e

package e2e

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
)

var transferCode = regexp.MustCompile(`code (\d{4})`)

// The transfer moves files between two accounts with no room in common, each on a pc with
// its room network up.
type transferRig struct {
	sender, receiver  *client
	sendPC, receivePC *pc
	savedDir          string
}

func newTransferRig(t *testing.T, sender, receiver string, before func(sendPC, receivePC *pc)) *transferRig {
	t.Helper()
	r := &transferRig{sender: signUpOn(t, roomsAPI, sender), receiver: signUpOn(t, roomsAPI, receiver)}
	// Where the app saves what it receives.
	r.savedDir = filepath.Join(r.receiver.home, "Downloads", "Shade")
	r.sendPC, r.receivePC = startPC(t, 1), startPC(t, 2)
	if before != nil {
		before(r.sendPC, r.receivePC)
	}
	appS, appR := r.sendPC.roomsUp(t, r.sender.sessionToken(t)), r.receivePC.roomsUp(t, r.receiver.sessionToken(t))
	appS.waitConnected(t, 0)
	appR.waitConnected(t, 0)
	return r
}

// folder writes files (name → size) under a folder of the sender's and returns it.
func (r *transferRig) folder(t *testing.T, files map[string]int) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "fotos")
	for name, size := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		data := make([]byte, size)
		_, _ = rand.Read(data)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// start sends paths from the sender's app and receives them in the receiver's with the code,
// accepting; it returns both runs.
func (r *transferRig) start(t *testing.T, paths ...string) (send, receive *client) {
	t.Helper()
	send = r.sendPC.app(t, r.sender, append([]string{"send"}, paths...)...)
	return send, r.receive(t, send, 1)
}

// receive types the nth code send prints in the receiver's app, accepting.
func (r *transferRig) receive(t *testing.T, send *client, nth int) *client {
	t.Helper()
	var codes [][]string
	if err := waitUntil(3*waitTimeout, func() bool {
		codes = transferCode.FindAllStringSubmatch(send.out.String(), -1)
		return len(codes) >= nth
	}); err != nil {
		t.Fatalf("the sender's app printed %d codes, want %d:\n%s", len(codes), nth, send.out.String())
	}
	return r.receivePC.app(t, r.receiver, "receive", codes[nth-1][1])
}

func hashes(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		rel, _ := filepath.Rel(root, path)
		out[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

const mb = 1 << 20

func TestTransferMovesAFolderDirectly(t *testing.T) {
	r := newTransferRig(t, "envia@e2e.test", "recebe@e2e.test", nil)
	folder := r.folder(t, map[string]int{"a.jpg": 8 * mb, "b.txt": 10, "viagem/c.jpg": 4 * mb})

	before := relayBytes(t)
	send, receive := r.start(t, folder)
	if code := receive.exitCodeWithin(t, 2*waitTimeout); code != 0 {
		t.Fatalf("the receive exited %d", code)
	}
	if code := send.exitCode(t); code != 0 {
		t.Fatalf("the send exited %d", code)
	}

	if got, want := hashes(t, filepath.Join(r.savedDir, "fotos")), hashes(t, folder); !maps.Equal(got, want) {
		t.Fatalf("saved %v, want %v", got, want)
	}
	if grew := relayBytes(t) - before; grew > mb {
		t.Errorf("wg1 carried %d bytes during a 12 MB transfer", grew)
	}
	for _, said := range []struct {
		name string
		c    *client
		want string
	}{
		{"receive", receive, "offer from envia: 3 files"},
		{"send", send, "claimed by recebe"},
		{"send", send, "sent 3 files to recebe"},
	} {
		if !strings.Contains(said.c.out.String(), said.want) {
			t.Errorf("the %s never said %q:\n%s", said.name, said.want, said.c.out.String())
		}
	}
}

// The sender has every room off, and even the room interface down, which the app brings back up.
func TestTransferNeedsNoRoomOnAndTurnsNoneOn(t *testing.T) {
	r := newTransferRig(t, "envia4@e2e.test", "recebe4@e2e.test", nil)
	joinRoom(t, r.sender, r.receiver)
	joinRoom(t, r.sender, r.receiver)
	service := r.sendPC.dial(t)
	service.send(t, control.Request{Op: control.OpRoomsRefresh})
	off := map[string]string{}
	for id := range addressesByRoom(t, service.waitConnected(t, 2)) {
		r.sendPC.click(t, r.sender, "room-off", id)
		off[id] = "switched off"
	}
	service.send(t, control.Request{Op: control.OpRoomsDown})
	service.waitEvent(t, "the room interface down", func(e control.Event) bool {
		return e.Rooms != nil && e.Rooms.State == roomsupervisor.StateStopped
	})

	folder := r.folder(t, map[string]int{"a.jpg": 4 * mb})
	send, receive := r.start(t, folder)
	if code := receive.exitCodeWithin(t, 2*waitTimeout); code != 0 {
		t.Fatalf("the receive exited %d", code)
	}
	if code := send.exitCode(t); code != 0 {
		t.Fatalf("the send exited %d", code)
	}
	if got, want := hashes(t, filepath.Join(r.savedDir, "fotos")), hashes(t, folder); !maps.Equal(got, want) {
		t.Fatalf("saved %v, want %v", got, want)
	}

	// Everything the service said since the transfer began, up to the pair leaving.
	paired := false
	service.waitEvent(t, "the pair off the interface", func(e control.Event) bool {
		if e.Rooms == nil {
			return false
		}
		if len(e.Rooms.Addresses) > 0 {
			t.Fatalf("a room came on during the transfer: %+v", e.Rooms)
		}
		paired = paired || len(e.Rooms.DirectPairs) > 0
		return paired && len(e.Rooms.DirectPairs) == 0
	})
	r.sendPC.dial(t).waitConnected(t, 0)
	r.receivePC.waitStatuses(t, r.receiver, "envia4", off)
}

func TestTransferFailsWithoutADirectPath(t *testing.T) {
	r := newTransferRig(t, "envia2@e2e.test", "recebe2@e2e.test", func(sendPC, _ *pc) { blockDirect(t, sendPC) })
	folder := r.folder(t, map[string]int{"a.jpg": 4 * mb})

	before := relayBytes(t)
	started := time.Now()
	send, receive := r.start(t, folder)
	if code := receive.exitCodeWithin(t, 2*waitTimeout); code == 0 {
		t.Fatal("the receive succeeded with the UDP between the pcs blocked")
	}
	if took := time.Since(started); took > 40*time.Second {
		t.Errorf("the receive took %v to give up", took)
	}
	if !strings.Contains(receive.out.String(), "não deu para conectar direto com o outro PC em 30 segundos") {
		t.Errorf("the receive did not say there was no direct path")
	}
	if code := send.exitCode(t); code == 0 {
		t.Error("the send succeeded with the UDP between the pcs blocked")
	}
	if entries, _ := os.ReadDir(r.savedDir); len(entries) != 0 {
		t.Errorf("saved %d entries", len(entries))
	}
	if grew := relayBytes(t) - before; grew > mb/4 {
		t.Errorf("wg1 carried %d bytes during a failed 4 MB transfer", grew)
	}
}

func TestTransferCutMidwayLeavesNothingAndGoesAgainWithAnotherCode(t *testing.T) {
	r := newTransferRig(t, "envia3@e2e.test", "recebe3@e2e.test", func(_, receivePC *pc) { receivePC.slowDown(t, "16mbit") })
	folder := r.folder(t, map[string]int{"filme.mkv": 64 * mb})

	send := r.sendPC.app(t, r.sender, "send-again", folder)
	receive := r.receive(t, send, 1)
	moving := regexp.MustCompile(`\s([1-9]\d?)%`)
	if err := waitUntil(2*waitTimeout, func() bool { return moving.MatchString(receive.out.String()) }); err != nil {
		t.Fatalf("the transfer never got going:\n%s", receive.out.String())
	}
	unblock := blockDirect(t, r.receivePC)

	if code := receive.exitCodeWithin(t, 3*waitTimeout); code == 0 {
		t.Fatal("the receive succeeded with the path cut")
	}
	if !strings.Contains(receive.out.String(), "ficou parada tempo demais") {
		t.Errorf("the receive did not say the transfer stalled")
	}
	if err := waitUntil(3*waitTimeout, func() bool { return strings.Contains(send.out.String(), "stopped:") }); err != nil {
		t.Fatalf("the send never stopped with the path cut:\n%s", send.out.String())
	}
	var left []string
	_ = filepath.WalkDir(r.savedDir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && path != r.savedDir {
			left = append(left, path)
		}
		return nil
	})
	if len(left) != 0 {
		t.Errorf("left behind %q", slices.Sorted(slices.Values(left)))
	}

	unblock()
	receive = r.receive(t, send, 2)
	if code := receive.exitCodeWithin(t, 3*waitTimeout); code != 0 {
		t.Fatalf("the receive with another code exited %d", code)
	}
	if code := send.exitCode(t); code != 0 {
		t.Fatalf("the send with another code exited %d", code)
	}
	if got, want := hashes(t, filepath.Join(r.savedDir, "fotos")), hashes(t, folder); !maps.Equal(got, want) {
		t.Errorf("saved %v, want %v", got, want)
	}
}
