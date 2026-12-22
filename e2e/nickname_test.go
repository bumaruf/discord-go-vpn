//go:build e2e

package e2e

import (
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
)

// TestANewNicknameMovesTheRoomName has one person change their nickname with both in the room: the
// other's PC follows by itself, reaching them by the new name and no longer by the old one.
func TestANewNicknameMovesTheRoomName(t *testing.T) {
	nina, otto := signUpOn(t, roomsAPI, "nina@e2e.test"), signUpOn(t, roomsAPI, "otto@e2e.test")
	joinRoom(t, nina, otto)
	pcA, pcB := startPC(t, 1), startPC(t, 2)
	appA, appB := pcA.roomsUp(t, nina.sessionToken(t)), pcB.roomsUp(t, otto.sessionToken(t))
	rooms := addressesByRoom(t, appA.waitConnected(t, 1))
	appB.waitConnected(t, 1)
	var room, address string
	for room, address = range rooms {
	}
	pcB.waitName(t, "nina.shade", address)

	refused := nina.next(t, "rename", "Ótto")
	if code := refused.exitCode(t); code == 0 || !strings.Contains(refused.out.String(), "otto.shade já é de outra pessoa na sala Jogo") {
		t.Fatalf("taking a room-mate's name exited %d:\n%s", code, refused.out.String())
	}

	rename := nina.next(t, "rename", "Nina Souza")
	if code := rename.exitCode(t); code != 0 || !strings.Contains(rename.out.String(), "renamed to Nina Souza nina-souza.shade") {
		t.Fatalf("the rename exited %d:\n%s", code, rename.out.String())
	}
	pcB.waitName(t, "nina-souza.shade", address)
	waitReach(t, pcB, pcA, address)
	pcB.waitName(t, "nina.shade", "")
	pcA.waitName(t, "nina-souza.shade", address)
	pcB.waitStatuses(t, otto, "Nina Souza", map[string]string{room: "online"})

	if !slices.ContainsFunc(allRooms(t), func(r apiclient.Room) bool {
		return r.ID == room && slices.ContainsFunc(r.Members, func(m apiclient.Member) bool { return m.Nickname == "Nina Souza" })
	}) {
		t.Error("the panel's rooms don't show the new nickname")
	}
	var panel struct{ Accounts []struct{ Nickname string } }
	admin(t, http.MethodGet, "/admin/accounts", nil, &panel)
	if !slices.Contains(panel.Accounts, struct{ Nickname string }{"Nina Souza"}) {
		t.Errorf("the panel's accounts = %+v", panel.Accounts)
	}
	type line struct {
		ActorNickname string `json:"actor_nickname"`
	}
	var activity struct{ Events []line }
	askProvisiond(t, otto.sessionToken(t), http.MethodGet, "/v2/activity", nil, &activity)
	if !slices.Contains(activity.Events, line{"Nina Souza"}) || slices.Contains(activity.Events, line{"nina"}) {
		t.Errorf("the activity = %+v", activity.Events)
	}
}

// TestANewAccountChoosesItsNickname signs up, is kept out of rooms until it has a nickname, and
// isn't asked for it again on another PC.
func TestANewAccountChoosesItsNickname(t *testing.T) {
	const email = "novata@e2e.test"
	novata := newAccount(t, publicAPI, email)
	stored := func() string {
		t.Helper()
		var panel struct {
			Accounts []struct{ Email, Nickname string }
		}
		admin(t, http.MethodGet, "/admin/accounts", nil, &panel)
		for _, a := range panel.Accounts {
			if a.Email == email {
				return a.Nickname
			}
		}
		t.Fatalf("no account for %s", email)
		return ""
	}
	if got := stored(); got != "" {
		t.Errorf("the server made up the nickname %q", got)
	}
	create := novata.next(t, "create-room", "Cedo demais")
	if code := create.exitCode(t); code == 0 || !strings.Contains(create.out.String(), "escolha um apelido") {
		t.Errorf("creating a room without a nickname exited %d:\n%s", code, create.out.String())
	}

	rename := novata.next(t, "rename", "Nova Ata")
	if code := rename.exitCode(t); code != 0 {
		t.Fatalf("choosing the nickname exited %d:\n%s", code, rename.out.String())
	}
	if got := stored(); got != "Nova Ata" {
		t.Errorf("stored nickname = %q", got)
	}
	joinRoom(t, novata)
	logIn(t, publicAPI, email, "Nova Ata")
}

// waitName waits until the pc's rooms answer for name with address, or no longer at all when it
// is empty.
func (p *pc) waitName(t *testing.T, name, address string) {
	t.Helper()
	var out string
	if err := waitFor(func() bool {
		raw, err := exec.Command("ip", "netns", "exec", p.netns, filepath.Join(env.bin, "probe"), "resolve", name).CombinedOutput()
		out = strings.TrimSpace(string(raw))
		if address == "" {
			return err != nil && strings.Contains(out, "no such host")
		}
		return err == nil && out == address
	}); err != nil {
		t.Fatalf("pc %d resolves %s as %q, want %q", p.n, name, out, address)
	}
}
