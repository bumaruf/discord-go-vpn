package httpapi

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms/roomstest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/store"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard/wireguardtest"
)

// withRooms adds rooms on a fake wg1 to the account server.
func (as *accountServer) withRooms() *wireguardtest.Fake {
	wg1 := wireguardtest.NewFake()
	as.roomEvents = rooms.NewBroker()
	as.roomConns = rooms.NewConnections(wg1, as.clock.now)
	as.rooms = rooms.New(rooms.Options{Store: roomstest.New(), Policy: as.settings.RoomPolicy, Notifier: refreshNow{as.roomConns}, Broker: as.roomEvents, Now: as.clock.now, Random: rand.Reader})
	as.roomConns.SetSource(as.rooms)
	as.roomConns.SetBroker(as.roomEvents)
	as.roomsEndpoint = "203.0.113.1:51822"
	as.roomsPublicKey = "rooms-public-key"
	return wg1
}

type refreshNow struct{ c *rooms.Connections }

func (n refreshNow) Joined(accountID, _ string) { n.c.Refresh(accountID) }
func (n refreshNow) Left(accountID, _ string)   { n.c.Refresh(accountID) }

func (as *accountServer) authed(t *testing.T, method, path, token string, body any) *http.Request {
	t.Helper()
	req := postRequest(t, path, body)
	req.Method = method
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

func TestRoomRoutes(t *testing.T) {
	as := newAccountServer(t)
	wg1 := as.withRooms()
	as.store.AddAccount(account.Account{Email: "otavio@exemplo.com", Nickname: "otavio"})
	as.store.AddAccount(account.Account{Email: "lucas@exemplo.com", Nickname: "lucas"})
	otavio := as.sessionFor(t, "otavio@exemplo.com")
	lucas := as.sessionFor(t, "lucas@exemplo.com")

	rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms", otavio, createRoomRequest{Name: "Sexta do Valheim", MaxMembers: 5}))
	if rec.Code != http.StatusOK {
		t.Fatalf("create = %d %q", rec.Code, rec.Body.String())
	}
	room := decode[roomJSON](t, rec.Body.Bytes())
	if room.Subnet != "10.20.1.0/24" || len(room.Code) != 7 || room.Members[0].Address != "10.20.1.1" || !room.Members[0].Owner {
		t.Errorf("room = %+v", room)
	}

	rec = as.serve(as.authed(t, http.MethodGet, "/v2/room-codes/"+room.Code, lucas, nil))
	if p := decode[roomPreviewJSON](t, rec.Body.Bytes()); p.OwnerNickname != "otavio" || p.Members != 1 {
		t.Errorf("preview = %d %+v", rec.Code, p)
	}

	rec = as.serve(as.authed(t, http.MethodPost, "/v2/rooms/join", lucas, joinRoomRequest{Code: room.Code}))
	if joined := decode[roomJSON](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(joined.Members) != 2 {
		t.Fatalf("join = %d %q", rec.Code, rec.Body.String())
	}

	rec = as.serve(as.authed(t, http.MethodPost, "/v2/rooms/connection", lucas, roomConnectRequest{PubKey: testPublicKey(9), Label: "pc"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("connect = %d %q", rec.Code, rec.Body.String())
	}
	conn := decode[roomConnectResponse](t, rec.Body.Bytes())
	if len(conn.Addresses) != 1 || conn.Addresses[0] != "10.20.1.2/32" || conn.Routes[0] != "10.20.1.0/24" || conn.Endpoint != "203.0.113.1:51822" {
		t.Errorf("connection = %+v", conn)
	}
	if _, ok := wg1.AllowedIPs(testPublicKey(9)); !ok {
		t.Error("no peer on wg1")
	}

	rec = as.serve(as.authed(t, http.MethodGet, "/v2/rooms", otavio, nil))
	list := decode[roomsResponse](t, rec.Body.Bytes())
	if len(list.Rooms) != 1 || !list.Rooms[0].Members[1].Online || list.Rooms[0].Members[0].Online {
		t.Errorf("list = %+v", list)
	}

	if rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms/"+room.ID+"/kick", lucas, accountIDRequest{AccountID: room.OwnerID})); rec.Code != http.StatusForbidden {
		t.Errorf("kick by a member = %d, want 403", rec.Code)
	}
	if rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms/"+room.ID+"/kick", otavio, accountIDRequest{AccountID: list.Rooms[0].Members[1].AccountID})); rec.Code != http.StatusOK {
		t.Errorf("kick = %d %q", rec.Code, rec.Body.String())
	}

	rec = as.serve(as.authed(t, http.MethodPost, "/v2/rooms/connection/renew", lucas, leaseIDRequest{ID: conn.ID}))
	if renewed := decode[roomRenewResponse](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(renewed.Addresses) != 0 {
		t.Errorf("renew after the kick = %d %+v", rec.Code, renewed)
	}

	if rec := as.serve(as.authed(t, http.MethodDelete, "/v2/rooms/"+room.ID, otavio, nil)); rec.Code != http.StatusOK {
		t.Errorf("delete = %d", rec.Code)
	}
	if rec := as.serve(as.authed(t, http.MethodGet, "/v2/rooms/"+room.ID, otavio, nil)); rec.Code != http.StatusNotFound {
		t.Errorf("get after delete = %d, want 404", rec.Code)
	}
}

func TestRoomConnectRefusesAnotherAccountsKey(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	as.roomsPublicKey = testPublicKey(200)
	as.store.AddAccount(account.Account{Email: "otavio@exemplo.com"})
	as.store.AddAccount(account.Account{Email: "lucas@exemplo.com"})
	otavio := as.sessionFor(t, "otavio@exemplo.com")
	lucas := as.sessionFor(t, "lucas@exemplo.com")

	if rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms/connection", otavio, roomConnectRequest{PubKey: testPublicKey(9)})); rec.Code != http.StatusOK {
		t.Fatalf("connect = %d %q", rec.Code, rec.Body.String())
	}
	rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms/connection", lucas, roomConnectRequest{PubKey: testPublicKey(9)}))
	if rec.Code != http.StatusConflict {
		t.Errorf("connect with another account's key = %d %q, want 409", rec.Code, rec.Body.String())
	}
	if rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms/connection", lucas, roomConnectRequest{PubKey: as.roomsPublicKey})); rec.Code != http.StatusConflict {
		t.Errorf("connect with the server's own key = %d %q, want 409", rec.Code, rec.Body.String())
	}
}

func TestRoomConnectRefusesABlockedDevice(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	bia := as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")
	as.testServer.store = deviceStore{blocked: func(d store.Device) (bool, error) {
		return d.AccountID == bia.ID && d.Label == "PC-Bia", nil
	}}

	rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms/connection", token, roomConnectRequest{PubKey: testPublicKey(9), Label: "PC-Bia"}))
	if rec.Code != http.StatusLocked || !strings.Contains(rec.Body.String(), "bloqueado") {
		t.Errorf("connect from a blocked device = %d %q, want 423", rec.Code, rec.Body.String())
	}
	if _, connected := as.roomConns.Get(bia.ID); connected {
		t.Error("the blocked device got a room connection")
	}
	if rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms/connection", token, roomConnectRequest{PubKey: testPublicKey(9), Label: "Notebook"})); rec.Code != http.StatusOK {
		t.Errorf("connect from another device = %d %q", rec.Code, rec.Body.String())
	}
}

func TestRoomConnectWorksWhenTheBlockCantBeChecked(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")
	as.testServer.store = deviceStore{blocked: func(store.Device) (bool, error) { return false, errors.New("atlas down") }}

	if rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms/connection", token, roomConnectRequest{PubKey: testPublicKey(9), Label: "PC-Bia"})); rec.Code != http.StatusOK {
		t.Errorf("connect with the database down = %d %q, want 200 like a lease", rec.Code, rec.Body.String())
	}
}

func TestBlockingADeviceDropsItsRoomConnection(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	as.config.PanelSecret = "panel-secret-for-tests"
	bia := as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")
	if rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms/connection", token, roomConnectRequest{PubKey: testPublicKey(9), Label: "PC-Bia"})); rec.Code != http.StatusOK {
		t.Fatalf("connect = %d %q", rec.Code, rec.Body.String())
	}

	blocks := func(label string) bool {
		as.testServer.store = &deviceBlockStore{device: store.Device{AccountID: bia.ID, Label: label}}
		rec := as.serve(adminRequest(http.MethodPost, blockPath("device-1"), "panel-secret-for-tests"))
		assertStatus(t, rec, http.StatusOK)
		_, connected := as.roomConns.Get(bia.ID)
		return !connected
	}
	if blocks("Notebook") {
		t.Fatal("blocking another device of the account dropped the room connection")
	}
	if !blocks("pc-bia") {
		t.Error("the blocked device kept its room connection")
	}
}

func TestValidKeyIsCanonical(t *testing.T) {
	key := testPublicKey(0)
	// Same 32 bytes, nonzero padding bits: a second spelling that string comparisons miss.
	other := key[:len(key)-2] + "B="
	if !validKey(key) || validKey(other) {
		t.Errorf("validKey(%q) = %v, validKey(%q) = %v; want true, false", key, validKey(key), other, validKey(other))
	}
}

func TestRoomRoutesWithoutRooms(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	token := as.sessionFor(t, "bia@exemplo.com")
	if rec := as.serve(as.authed(t, http.MethodGet, "/v2/rooms", token, nil)); rec.Code != http.StatusNotFound {
		t.Errorf("rooms without wg1 = %d, want 404", rec.Code)
	}
}

func TestRoomContractFixtures(t *testing.T) {
	t.Run("rooms", func(t *testing.T) { contracttest.AssertRoundTrip[roomsResponse](t, "rooms.json") })
	t.Run("create room", func(t *testing.T) { contracttest.AssertRoundTrip[createRoomRequest](t, "room-create.json") })
	t.Run("preview", func(t *testing.T) { contracttest.AssertRoundTrip[roomPreviewJSON](t, "room-preview.json") })
	t.Run("connect", func(t *testing.T) { contracttest.AssertRoundTrip[roomConnectResponse](t, "room-connect-response.json") })
	t.Run("renew", func(t *testing.T) { contracttest.AssertRoundTrip[roomRenewResponse](t, "room-renew-response.json") })
}

func TestRoomEventsAndActivity(t *testing.T) {
	as := newAccountServer(t)
	as.withRooms()
	as.store.AddAccount(account.Account{Email: "otavio@exemplo.com", Nickname: "otavio"})
	as.store.AddAccount(account.Account{Email: "lucas@exemplo.com", Nickname: "lucas"})
	otavio := as.sessionFor(t, "otavio@exemplo.com")
	lucas := as.sessionFor(t, "lucas@exemplo.com")

	rec := as.serve(as.authed(t, http.MethodPost, "/v2/rooms", otavio, createRoomRequest{Name: "Sexta"}))
	room := decode[roomJSON](t, rec.Body.Bytes())
	as.serve(as.authed(t, http.MethodPost, "/v2/rooms/join", lucas, joinRoomRequest{Code: room.Code}))

	srv := httptest.NewServer(as.routes())
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/v2/events", nil)
	req.Header.Set("Authorization", "Bearer "+otavio)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	events := bufio.NewReader(resp.Body)
	next := func() (string, string) {
		t.Helper()
		var name, data string
		for {
			line, err := events.ReadString('\n')
			if err != nil {
				t.Fatalf("reading the stream: %v", err)
			}
			line = strings.TrimRight(line, "\n")
			switch {
			case strings.HasPrefix(line, "event: "):
				name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				data = strings.TrimPrefix(line, "data: ")
			case line == "" && name != "":
				return name, data
			}
		}
	}
	if name, data := next(); name != "peers" || data != `{"peers":[]}` {
		t.Errorf("first event = %s %s", name, data)
	}

	rec = as.serve(as.authed(t, http.MethodPost, "/v2/rooms/connection", lucas, roomConnectRequest{PubKey: testPublicKey(9), P2P: true, LANEndpoints: []string{"192.168.0.10:51900"}}))
	if rec.Code != http.StatusOK {
		t.Fatalf("connect = %d %q", rec.Code, rec.Body.String())
	}
	if name, _ := next(); name != "rooms" {
		t.Errorf("after lucas connected = %s, want rooms, for his status", name)
	}
	if name, data := next(); name != "peers" || !strings.Contains(data, `"addresses":["10.20.1.2"]`) || strings.Contains(data, "lan_endpoints") {
		t.Errorf("after lucas connected = %s %s", name, data)
	}

	as.serve(as.authed(t, http.MethodPatch, "/v2/rooms/"+room.ID, otavio, createRoomRequest{Name: "Sexta do Valheim"}))
	if name, _ := next(); name != "rooms" {
		t.Errorf("after the rename = %s, want rooms", name)
	}

	rec = as.serve(as.authed(t, http.MethodGet, "/v2/rooms/peers", lucas, nil))
	if peers := decode[roomPeersResponse](t, rec.Body.Bytes()); rec.Code != http.StatusOK || len(peers.Peers) != 0 {
		t.Errorf("lucas's peers = %d %+v", rec.Code, peers)
	}

	rec = as.serve(as.authed(t, http.MethodGet, "/v2/activity?limit=2", lucas, nil))
	activity := decode[activityResponse](t, rec.Body.Bytes())
	if len(activity.Events) != 2 || activity.Events[0].Kind != "renamed" || activity.Events[0].RoomName != "Sexta do Valheim" || activity.Events[1].ActorNickname != "lucas" {
		t.Errorf("activity = %+v", activity)
	}
}

func TestRoomEventContractFixtures(t *testing.T) {
	t.Run("connect request", func(t *testing.T) { contracttest.AssertRoundTrip[roomConnectRequest](t, "room-connect-request.json") })
	t.Run("renew request", func(t *testing.T) { contracttest.AssertRoundTrip[roomRenewRequest](t, "room-renew-request.json") })
	t.Run("peers", func(t *testing.T) { contracttest.AssertRoundTrip[roomPeersResponse](t, "room-peers.json") })
	t.Run("activity", func(t *testing.T) { contracttest.AssertRoundTrip[activityResponse](t, "room-activity.json") })
}
