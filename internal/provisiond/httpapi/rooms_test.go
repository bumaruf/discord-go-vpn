package httpapi

import (
	"crypto/rand"
	"net/http"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms/roomstest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard/wireguardtest"
)

// withRooms adds rooms on a fake wg1 to the account server.
func (as *accountServer) withRooms() *wireguardtest.Fake {
	wg1 := wireguardtest.NewFake()
	as.roomConns = rooms.NewConnections(wg1, as.clock.now)
	as.rooms = rooms.New(rooms.Options{Store: roomstest.New(), Notifier: refreshNow{as.roomConns}, Now: as.clock.now, Random: rand.Reader})
	as.roomConns.SetSource(as.rooms)
	as.roomsEndpoint = "203.0.113.1:51822"
	as.roomsPublicKey = "rooms-public-key"
	return wg1
}

type refreshNow struct{ c *rooms.Connections }

func (n refreshNow) MembershipChanged(accountID string) { n.c.Refresh(accountID) }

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
