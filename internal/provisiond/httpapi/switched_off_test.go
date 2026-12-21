package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard/wireguardtest"
)

// twoRooms is otavio and lucas in rooms x and y, with otavio at .1 and lucas at .2 of both.
type twoRooms struct {
	*accountServer
	wg1           *wireguardtest.Fake
	otavio, lucas string
	x, y          roomJSON
}

func newTwoRooms(t *testing.T) *twoRooms {
	t.Helper()
	as := newAccountServer(t)
	w := &twoRooms{accountServer: as, wg1: as.withRooms()}
	as.store.AddAccount(account.Account{Email: "otavio@exemplo.com", Nickname: "otavio"})
	as.store.AddAccount(account.Account{Email: "lucas@exemplo.com", Nickname: "lucas"})
	w.otavio, w.lucas = as.sessionFor(t, "otavio@exemplo.com"), as.sessionFor(t, "lucas@exemplo.com")
	w.x, w.y = w.createShared(t, "X"), w.createShared(t, "Y")
	return w
}

func (w *twoRooms) createShared(t *testing.T, name string) roomJSON {
	t.Helper()
	room := decode[roomJSON](t, w.call(t, http.MethodPost, "/v2/rooms", w.otavio, createRoomRequest{Name: name}).Body.Bytes())
	return decode[roomJSON](t, w.call(t, http.MethodPost, "/v2/rooms/join", w.lucas, joinRoomRequest{Code: room.Code}).Body.Bytes())
}

func (w *twoRooms) call(t *testing.T, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	rec := w.serve(w.authed(t, method, path, token, body))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s = %d %q", method, path, rec.Code, rec.Body.String())
	}
	return rec
}

func (w *twoRooms) connect(t *testing.T, token string, key byte, extra string) roomConnectResponse {
	t.Helper()
	body := json.RawMessage(fmt.Sprintf(`{"pubkey": %q, "label": "pc", "p2p": true%s}`, testPublicKey(key), extra))
	return decode[roomConnectResponse](t, w.call(t, http.MethodPost, "/v2/rooms/connection", token, body).Body.Bytes())
}

func (w *twoRooms) renew(t *testing.T, token, id, extra string) roomRenewResponse {
	t.Helper()
	body := json.RawMessage(fmt.Sprintf(`{"id": %q, "direct": []%s}`, id, extra))
	return decode[roomRenewResponse](t, w.call(t, http.MethodPost, "/v2/rooms/connection/renew", token, body).Body.Bytes())
}

// subscribe returns each member's signals, by nickname.
func (w *twoRooms) subscribe(t *testing.T) map[string]*rooms.Subscription {
	t.Helper()
	subs := map[string]*rooms.Subscription{}
	for _, m := range w.x.Members {
		sub, unsubscribe := w.roomEvents.Subscribe(m.AccountID)
		t.Cleanup(unsubscribe)
		subs[m.Nickname] = sub
	}
	return subs
}

func switchedOff(ids ...string) string {
	list, _ := json.Marshal(append([]string{}, ids...))
	return `, "switched_off": ` + string(list)
}

// status is how the member shows in the room to the holder of the session.
func (w *twoRooms) status(t *testing.T, token, roomID, nickname string) string {
	t.Helper()
	room := decode[roomJSON](t, w.call(t, http.MethodGet, "/v2/rooms/"+roomID, token, nil).Body.Bytes())
	for _, m := range room.Members {
		if m.Nickname == nickname {
			return map[[2]bool]string{{true, false}: "online", {false, true}: "switched off", {false, false}: "offline"}[[2]bool{m.Online, m.SwitchedOff}]
		}
	}
	return "absent"
}

// reaches is the addresses of the other member that the session's app is given.
func (w *twoRooms) reaches(t *testing.T, token string) []string {
	t.Helper()
	var out []string
	for _, p := range decode[roomPeersResponse](t, w.call(t, http.MethodGet, "/v2/rooms/peers", token, nil).Body.Bytes()).Peers {
		for _, a := range p.Addresses {
			out = append(out, a.String())
		}
	}
	return out
}

func assertAddresses(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestSwitchedOffWhenConnecting(t *testing.T) {
	w := newTwoRooms(t)
	for name, extra := range map[string]string{"absent": "", "empty": switchedOff()} {
		conn := w.connect(t, w.otavio, 1, extra)
		assertAddresses(t, name+": addresses", conn.Addresses, "10.20.1.1/32", "10.20.2.1/32")
	}

	conn := w.connect(t, w.otavio, 1, switchedOff(w.x.ID, "not-a-room"))
	assertAddresses(t, "addresses", conn.Addresses, "10.20.2.1/32")
	assertAddresses(t, "routes", conn.Routes, "10.20.2.0/24")
	for room, want := range map[string]string{w.x.ID: "switched off", w.y.ID: "online"} {
		if got := w.status(t, w.lucas, room, "otavio"); got != want {
			t.Errorf("otavio in %s = %s, want %s", room, got, want)
		}
	}
	if got := w.status(t, w.otavio, w.x.ID, "lucas"); got != "offline" {
		t.Errorf("lucas without a connection = %s, want offline", got)
	}
}

func TestRenewSwitchesRooms(t *testing.T) {
	w := newTwoRooms(t)
	otavio, lucas := w.connect(t, w.otavio, 1, ""), w.connect(t, w.lucas, 2, "")
	assertAddresses(t, "lucas reaches", w.reaches(t, w.lucas), "10.20.1.1", "10.20.2.1")

	renewed := w.renew(t, w.otavio, otavio.ID, switchedOff(w.x.ID, "not-a-room"))
	assertAddresses(t, "addresses", renewed.Addresses, "10.20.2.1/32")
	assertAddresses(t, "routes", renewed.Routes, "10.20.2.0/24")
	assertAddresses(t, "lucas reaches", w.reaches(t, w.lucas), "10.20.2.1")
	assertAddresses(t, "otavio reaches", w.reaches(t, w.otavio), "10.20.2.2")
	if got := w.status(t, w.lucas, w.x.ID, "otavio"); got != "switched off" {
		t.Errorf("otavio in x = %s, want switched off", got)
	}
	if got := w.status(t, w.otavio, w.x.ID, "lucas"); got != "online" {
		t.Errorf("lucas in x, seen with x off = %s, want online", got)
	}

	assertAddresses(t, "absent keeps x off", w.renew(t, w.otavio, otavio.ID, "").Addresses, "10.20.2.1/32")
	assertAddresses(t, "null keeps x off", w.renew(t, w.otavio, otavio.ID, `, "switched_off": null`).Addresses, "10.20.2.1/32")

	w.renew(t, w.lucas, lucas.ID, switchedOff(w.y.ID))
	assertAddresses(t, "with no room on by both, lucas reaches", w.reaches(t, w.lucas))

	rec := w.call(t, http.MethodPost, "/v2/rooms/connection/renew", w.otavio, json.RawMessage(fmt.Sprintf(`{"id": %q%s}`, otavio.ID, switchedOff(w.x.ID, w.y.ID))))
	if got := rec.Body.String(); got != `{"addresses":[],"routes":[],"ttl_seconds":180}`+"\n" {
		t.Errorf("everything off = %s", got)
	}

	assertAddresses(t, "empty turns every room on", w.renew(t, w.otavio, otavio.ID, switchedOff()).Addresses, "10.20.1.1/32", "10.20.2.1/32")
	assertAddresses(t, "lucas reaches", w.reaches(t, w.lucas), "10.20.1.1")
}

func TestStatusChangesReachEveryMember(t *testing.T) {
	w := newTwoRooms(t)
	watch := w.subscribe(t)
	assertTold := func(what string, want bool) {
		t.Helper()
		for nickname, sub := range watch {
			if got := sub.Take()&rooms.SignalRooms != 0; got != want {
				t.Errorf("%s: %s told = %v, want %v", what, nickname, got, want)
			}
		}
	}

	lucas := w.connect(t, w.lucas, 2, switchedOff(w.x.ID, w.y.ID))
	assertTold("lucas connected with everything off", true)
	otavio := w.connect(t, w.otavio, 1, "")
	assertTold("otavio connected", true)

	w.renew(t, w.otavio, otavio.ID, "")
	w.renew(t, w.otavio, otavio.ID, switchedOff())
	w.renew(t, w.otavio, otavio.ID, switchedOff("not-a-room"))
	assertTold("renewals that change nothing", false)

	w.renew(t, w.otavio, otavio.ID, switchedOff(w.x.ID))
	assertTold("otavio turned x off, as lucas had", true)
	w.renew(t, w.otavio, otavio.ID, switchedOff(w.x.ID))
	w.renew(t, w.otavio, otavio.ID, "")
	w.renew(t, w.lucas, lucas.ID, "")
	assertTold("renewals repeating the rooms off", false)
	w.renew(t, w.otavio, otavio.ID, switchedOff())
	assertTold("otavio turned x on", true)

	w.call(t, http.MethodPost, "/v2/rooms/connection/close", w.otavio, leaseIDRequest{ID: otavio.ID})
	assertTold("otavio disconnected", true)
}

// A replaced device that renews takes the connection back, so a takeover that asks for
// renewals never settles while two accounts have two devices on.
func TestTakingOverDoesNotMakeReplacedDevicesRenew(t *testing.T) {
	w := newTwoRooms(t)
	w.connect(t, w.otavio, 1, "")
	subs := w.subscribe(t)

	w.connect(t, w.otavio, 2, "")
	for nickname, sub := range subs {
		if sub.Take()&rooms.SignalRooms != 0 {
			t.Errorf("%s was told to renew by a takeover that changed no status", nickname)
		}
	}

	w.connect(t, w.otavio, 3, switchedOff(w.x.ID))
	if subs["otavio"].Take()&rooms.SignalRooms != 0 {
		t.Error("the replaced device was told to renew, and would take the connection back")
	}
	if subs["lucas"].Take()&rooms.SignalRooms == 0 {
		t.Error("lucas wasn't told x is off on otavio's new device")
	}
}

func TestFailedSwitchKeepsTheConnection(t *testing.T) {
	w := newTwoRooms(t)
	conn := w.connect(t, w.otavio, 1, "")
	w.wg1.AddErr = errors.New("wg failed")
	// A 410 would make the app drop the connection and open another.
	rec := w.serve(w.authed(t, http.MethodPost, "/v2/rooms/connection/renew", w.otavio, roomRenewRequest{ID: conn.ID, SwitchedOff: []string{w.x.ID}}))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("renew with wg failing = %d %q, want 503", rec.Code, rec.Body.String())
	}
	w.wg1.AddErr = nil
	if got := w.status(t, w.lucas, w.x.ID, "otavio"); got != "online" {
		t.Errorf("otavio after the failed switch = %s, want online", got)
	}
	assertAddresses(t, "retrying", w.renew(t, w.otavio, conn.ID, switchedOff(w.x.ID)).Addresses, "10.20.2.1/32")
}

func TestSwitchedOffFitsEveryRoom(t *testing.T) {
	w := newTwoRooms(t)
	ids := make([]string, rooms.MaxRooms)
	for i := range ids {
		ids[i] = fmt.Sprintf("65f1a2b3c4d5e6f7a8b9%04x", i)
	}
	ids[len(ids)-1] = w.x.ID
	conn := w.connect(t, w.otavio, 1, switchedOff(ids...))
	assertAddresses(t, "connect", conn.Addresses, "10.20.2.1/32")
	ids[len(ids)-1] = w.y.ID
	assertAddresses(t, "renew", w.renew(t, w.otavio, conn.ID, switchedOff(ids...)).Addresses, "10.20.1.1/32")
}
