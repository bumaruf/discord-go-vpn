package httpapi

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/auth"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
)

type roomMemberJSON struct {
	AccountID   string `json:"account_id"`
	Nickname    string `json:"nickname"`
	Address     string `json:"address"`
	Owner       bool   `json:"owner"`
	Online      bool   `json:"online"`
	SwitchedOff bool   `json:"switched_off"`
	// NameTaken: the nickname's room name (internal/roomname) is another member's in this room.
	NameTaken bool `json:"name_taken"`
}

type roomJSON struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Code       string           `json:"code"`
	OwnerID    string           `json:"owner_id"`
	MaxMembers int              `json:"max_members"`
	Subnet     string           `json:"subnet"`
	CreatedAt  string           `json:"created_at"`
	Members    []roomMemberJSON `json:"members"`
}

type roomsResponse struct {
	Rooms []roomJSON `json:"rooms"`
}

type createRoomRequest struct {
	Name       string `json:"name"`
	MaxMembers int    `json:"max_members"`
}

type joinRoomRequest struct {
	Code string `json:"code"`
}

type roomPreviewJSON struct {
	Name          string `json:"name"`
	Code          string `json:"code"`
	OwnerNickname string `json:"owner_nickname"`
	Members       int    `json:"members"`
	MaxMembers    int    `json:"max_members"`
}

type accountIDRequest struct {
	AccountID string `json:"account_id"`
}

type roomConnectRequest struct {
	PubKey string `json:"pubkey"`
	Label  string `json:"label"`
	// P2P is whether the app tries direct connections; its endpoints are shared only then.
	P2P          bool     `json:"p2p"`
	LANEndpoints []string `json:"lan_endpoints"`
	// SwitchedOff lists the ids of the rooms turned off on the device.
	SwitchedOff []string `json:"switched_off,omitzero"`
}

type roomRenewRequest struct {
	ID string `json:"id"`
	// Direct lists the room-mates' public keys the app has a direct path to.
	Direct      []string `json:"direct"`
	SwitchedOff []string `json:"switched_off,omitzero"`
}

// maxRoomConnectionBody fits switched_off with every room there can be (rooms.MaxRooms).
const maxRoomConnectionBody = 32 << 10

// roomConnectResponse is the room interface's configuration: one address per room turned on,
// and its /24 routed to the server.
type roomConnectResponse struct {
	ID        string   `json:"id"`
	Addresses []string `json:"addresses"`
	Routes    []string `json:"routes"`
	ServerPub string   `json:"server_pubkey"`
	Endpoint  string   `json:"endpoint"`
	leaseTTL
}

type roomRenewResponse struct {
	Addresses []string `json:"addresses"`
	Routes    []string `json:"routes"`
	leaseTTL
}

func (s *server) roomRoutes() map[string]http.Handler {
	session := func(h http.HandlerFunc) http.Handler { return s.requireSession(s.requireRooms(h)) }
	return map[string]http.Handler{
		"GET /v2/rooms":                   session(s.handleListRooms),
		"POST /v2/rooms":                  session(s.handleCreateRoom),
		"POST /v2/rooms/join":             session(s.handleJoinRoom),
		"GET /v2/room-codes/{code}":       session(s.handlePreviewRoom),
		"GET /v2/rooms/{id}":              session(s.handleGetRoom),
		"PATCH /v2/rooms/{id}":            session(s.handleUpdateRoom),
		"DELETE /v2/rooms/{id}":           session(s.handleDeleteRoom),
		"POST /v2/rooms/{id}/leave":       session(s.handleLeaveRoom),
		"POST /v2/rooms/{id}/kick":        session(s.handleKickMember),
		"POST /v2/rooms/{id}/transfer":    session(s.handleTransferRoom),
		"POST /v2/rooms/{id}/code":        session(s.handleRotateRoomCode),
		"POST /v2/rooms/connection":       session(s.handleRoomConnect),
		"POST /v2/rooms/connection/renew": session(s.handleRoomRenew),
		"POST /v2/rooms/connection/close": session(s.handleRoomDisconnect),
		"GET /v2/rooms/peers":             session(s.handleRoomPeers),
		"GET /v2/activity":                session(s.handleActivity),
		"GET /v2/events":                  session(s.handleEvents),
	}
}

func (s *server) requireRooms(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.rooms == nil {
			http.Error(w, "salas não estão habilitadas neste servidor", http.StatusNotFound)
			return
		}
		next(w, r)
	}
}

func (s *server) roomAccount(r *http.Request) rooms.Account {
	a := identityFrom(r.Context()).Account
	return rooms.Account{ID: a.ID, Nickname: a.Nickname, Admin: a.Role == account.RoleAdmin}
}

// enteringAccount is roomAccount with the nickname of now, which may have changed since the
// request was authenticated. Callers hold nicknames.
func (s *server) enteringAccount(r *http.Request) rooms.Account {
	a := s.roomAccount(r)
	if id, ok, err := s.accounts.Authenticate(r.Context(), auth.BearerToken(r)); err == nil && ok {
		a.Nickname = id.Account.Nickname
	}
	return a
}

func (s *server) handleListRooms(w http.ResponseWriter, r *http.Request) {
	list, err := s.rooms.List(r.Context(), s.roomAccount(r).ID)
	if s.roomFailed(w, err) {
		return
	}
	out := roomsResponse{Rooms: make([]roomJSON, len(list))}
	for i, room := range list {
		out.Rooms[i] = s.toRoomJSON(room)
	}
	respond(w, out)
}

func (s *server) handleCreateRoom(w http.ResponseWriter, r *http.Request) {
	var p createRoomRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	s.nicknames.RLock()
	defer s.nicknames.RUnlock()
	room, err := s.rooms.Create(r.Context(), s.enteringAccount(r), p.Name, p.MaxMembers)
	if s.roomFailed(w, err) {
		return
	}
	respond(w, s.toRoomJSON(room))
}

func (s *server) handleJoinRoom(w http.ResponseWriter, r *http.Request) {
	var p joinRoomRequest
	if !decodeRequest(w, r, &p) || !s.allowRoomCode(w, r) {
		return
	}
	s.nicknames.RLock()
	defer s.nicknames.RUnlock()
	room, err := s.rooms.Join(r.Context(), s.enteringAccount(r), p.Code)
	if errors.Is(err, rooms.ErrNotFound) {
		s.roomCodeFailed(r)
	}
	if s.roomFailed(w, err) {
		return
	}
	respond(w, s.toRoomJSON(room))
}

func (s *server) handlePreviewRoom(w http.ResponseWriter, r *http.Request) {
	if !s.allowRoomCode(w, r) {
		return
	}
	p, err := s.rooms.Preview(r.Context(), r.PathValue("code"))
	if errors.Is(err, rooms.ErrNotFound) {
		s.roomCodeFailed(r)
	}
	if s.roomFailed(w, err) {
		return
	}
	respond(w, roomPreviewJSON{Name: p.Name, Code: rooms.FormatCode(p.Code), OwnerNickname: p.OwnerNickname, Members: p.MemberCount, MaxMembers: p.MaxMembers})
}

func (s *server) handleGetRoom(w http.ResponseWriter, r *http.Request) {
	room, err := s.rooms.Get(r.Context(), s.roomAccount(r).ID, r.PathValue("id"))
	if s.roomFailed(w, err) {
		return
	}
	respond(w, s.toRoomJSON(room))
}

func (s *server) handleUpdateRoom(w http.ResponseWriter, r *http.Request) {
	var p createRoomRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	accountID := s.roomAccount(r).ID
	if _, err := s.rooms.Update(r.Context(), accountID, r.PathValue("id"), p.Name, p.MaxMembers); s.roomFailed(w, err) {
		return
	}
	s.respondRoom(w, r, accountID)
}

func (s *server) handleDeleteRoom(w http.ResponseWriter, r *http.Request) {
	if s.roomFailed(w, s.rooms.Delete(r.Context(), s.roomAccount(r).ID, r.PathValue("id"))) {
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (s *server) handleLeaveRoom(w http.ResponseWriter, r *http.Request) {
	if s.roomFailed(w, s.rooms.Leave(r.Context(), s.roomAccount(r).ID, r.PathValue("id"))) {
		return
	}
	respond(w, map[string]bool{"ok": true})
}

func (s *server) handleKickMember(w http.ResponseWriter, r *http.Request) {
	var p accountIDRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	accountID := s.roomAccount(r).ID
	if s.roomFailed(w, s.rooms.Kick(r.Context(), accountID, r.PathValue("id"), p.AccountID)) {
		return
	}
	s.respondRoom(w, r, accountID)
}

func (s *server) handleTransferRoom(w http.ResponseWriter, r *http.Request) {
	var p accountIDRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	accountID := s.roomAccount(r).ID
	if _, err := s.rooms.Transfer(r.Context(), accountID, r.PathValue("id"), p.AccountID); s.roomFailed(w, err) {
		return
	}
	s.respondRoom(w, r, accountID)
}

func (s *server) handleRotateRoomCode(w http.ResponseWriter, r *http.Request) {
	accountID := s.roomAccount(r).ID
	if _, err := s.rooms.RotateCode(r.Context(), accountID, r.PathValue("id")); s.roomFailed(w, err) {
		return
	}
	s.respondRoom(w, r, accountID)
}

// respondRoom answers with the room as it stands after a change.
func (s *server) respondRoom(w http.ResponseWriter, r *http.Request, accountID string) {
	room, err := s.rooms.Get(r.Context(), accountID, r.PathValue("id"))
	if s.roomFailed(w, err) {
		return
	}
	respond(w, s.toRoomJSON(room))
}

const (
	keyTakenMessage             = "essa chave pública já está em uso; conecte de novo"
	roomConnectionFailedMessage = "não consegui conectar às salas agora; tente de novo em instantes"
)

func (s *server) handleRoomConnect(w http.ResponseWriter, r *http.Request) {
	var p roomConnectRequest
	if !decodeRequestUpTo(maxRoomConnectionBody, w, r, &p) {
		return
	}
	if !validKey(p.PubKey) {
		http.Error(w, "chave pública inválida", http.StatusBadRequest)
		return
	}
	if p.PubKey == s.roomsPublicKey {
		http.Error(w, keyTakenMessage, http.StatusConflict)
		return
	}
	accountID, label := s.roomAccount(r).ID, cleanLabel(p.Label)
	if s.roomDeviceBlocked(r.Context(), accountID, label) {
		// Not 401 or 403, which make the app sign out.
		http.Error(w, deviceBlockedMessage, http.StatusLocked)
		return
	}
	id, err := newID(s.random)
	if err != nil {
		http.Error(w, leaseFailedMessage, http.StatusInternalServerError)
		return
	}
	conn, err := s.roomConns.Connect(r.Context(), rooms.ConnectRequest{
		ID: id, AccountID: accountID, Label: label, PubKey: p.PubKey,
		P2P: p.P2P, LANEndpoints: p.LANEndpoints, SwitchedOff: p.SwitchedOff,
	})
	if errors.Is(err, rooms.ErrKeyTaken) {
		http.Error(w, keyTakenMessage, http.StatusConflict)
		return
	}
	if err != nil {
		log.Printf("rooms: connecting %s: %v", wireguard.ShortKey(p.PubKey), err)
		http.Error(w, roomConnectionFailedMessage, http.StatusServiceUnavailable)
		return
	}
	addresses, routes := connectionNetworks(conn)
	respond(w, roomConnectResponse{
		ID:        conn.ID,
		Addresses: addresses,
		Routes:    routes,
		ServerPub: s.roomsPublicKey,
		Endpoint:  s.roomsEndpoint,
		leaseTTL:  roomTTL(),
	})
}

func (s *server) handleRoomRenew(w http.ResponseWriter, r *http.Request) {
	var p roomRenewRequest
	if !decodeRequestUpTo(maxRoomConnectionBody, w, r, &p) {
		return
	}
	conn, err := s.roomConns.Renew(rooms.RenewRequest{
		ID: p.ID, AccountID: s.roomAccount(r).ID, Direct: p.Direct, SwitchedOff: p.SwitchedOff,
	})
	if errors.Is(err, rooms.ErrConnectionGone) {
		http.Error(w, "a conexão com as salas expirou ou foi aberta em outro PC", http.StatusGone)
		return
	}
	if err != nil {
		log.Printf("rooms: renewing %s: %v", p.ID, err)
		http.Error(w, roomConnectionFailedMessage, http.StatusServiceUnavailable)
		return
	}
	addresses, routes := connectionNetworks(conn)
	respond(w, roomRenewResponse{Addresses: addresses, Routes: routes, leaseTTL: roomTTL()})
}

func (s *server) handleRoomDisconnect(w http.ResponseWriter, r *http.Request) {
	var p leaseIDRequest
	if !decodeRequest(w, r, &p) {
		return
	}
	s.roomConns.Disconnect(p.ID, s.roomAccount(r).ID)
	respond(w, map[string]bool{"ok": true})
}

func roomTTL() leaseTTL {
	return leaseTTL{Seconds: int(rooms.ConnectionTTL.Seconds())}
}

func connectionNetworks(conn rooms.Connection) (addresses, routes []string) {
	on := conn.RoomsOn()
	addresses = make([]string, len(on))
	routes = make([]string, len(on))
	for i, m := range on {
		addresses[i] = m.Address.String() + "/32"
		routes[i] = m.Subnet.String()
	}
	return addresses, routes
}

func (s *server) toRoomJSON(room rooms.RoomWithMembers) roomJSON {
	out := roomJSON{
		ID:         room.ID,
		Name:       room.Name,
		Code:       rooms.FormatCode(room.Code),
		OwnerID:    room.OwnerID,
		MaxMembers: room.MaxMembers,
		Subnet:     room.Subnet().String(),
		CreatedAt:  room.CreatedAt.UTC().Format(time.RFC3339),
		Members:    make([]roomMemberJSON, len(room.Members)),
	}
	taken := rooms.NamesTaken(room.Members)
	for i, m := range room.Members {
		online, switchedOff := s.roomConns.Presence(m.AccountID, room.ID)
		out.Members[i] = roomMemberJSON{
			AccountID:   m.AccountID,
			Nickname:    m.Nickname,
			Address:     room.Address(m.Host).String(),
			Owner:       m.AccountID == room.OwnerID,
			Online:      online,
			SwitchedOff: switchedOff,
			NameTaken:   taken[m.AccountID],
		}
	}
	return out
}

func (s *server) roomFailed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	status, message := http.StatusServiceUnavailable, "não consegui falar com o banco agora; tente de novo em instantes"
	switch {
	case errors.Is(err, rooms.ErrNotFound):
		status, message = http.StatusNotFound, "sala não encontrada; confira o código"
	case errors.Is(err, rooms.ErrNotOwner):
		status, message = http.StatusForbidden, "só o dono da sala pode fazer isso"
	case errors.Is(err, rooms.ErrNotMember):
		status, message = http.StatusNotFound, "essa pessoa não está na sala"
	case errors.Is(err, rooms.ErrInvalidName):
		status, message = http.StatusBadRequest, "o nome da sala precisa ter de 1 a 40 caracteres"
	case errors.Is(err, rooms.ErrNoNickname):
		status, message = http.StatusConflict, "escolha um apelido antes de criar uma sala ou entrar em uma"
	case errors.Is(err, rooms.ErrInvalidLimit):
		status, message = http.StatusBadRequest, "o limite precisa ser de 2 a 253 pessoas, e não menor que quem já está na sala"
	case errors.Is(err, rooms.ErrFull):
		status, message = http.StatusConflict, "a sala está cheia"
	case errors.Is(err, rooms.ErrTooManyRooms):
		status, message = http.StatusConflict, "você já é dono do máximo de salas; apague uma para criar outra"
	case errors.Is(err, rooms.ErrNewOwnerTooManyRooms):
		status, message = http.StatusConflict, "essa pessoa já é dona do máximo de salas"
	case errors.Is(err, rooms.ErrNoFreeRoom):
		status, message = http.StatusServiceUnavailable, "o servidor está sem espaço para salas novas"
	case errors.Is(err, rooms.ErrNotAllowed):
		status, message = http.StatusForbidden, "neste servidor só administradores criam salas"
	case errors.Is(err, rooms.ErrOwnerCantLeave):
		status, message = http.StatusConflict, "o dono não sai da sala: passe a sala para outra pessoa ou apague"
	default:
		log.Printf("rooms: %v", err)
	}
	http.Error(w, message, status)
	return true
}

// roomCodeGuessers are who a wrong room code counts against: the account too, so changing address
// doesn't buy it more guesses.
func (s *server) roomCodeGuessers(r *http.Request) []string {
	return []string{s.visitorNetwork(r), "account:" + s.roomAccount(r).ID}
}

func (s *server) roomCodeFailed(r *http.Request) {
	for _, guesser := range s.roomCodeGuessers(r) {
		s.guesses.roomCodes.fail(guesser, s.now())
	}
}

// allowRoomCode answers 429 to who sent too many unknown room codes.
func (s *server) allowRoomCode(w http.ResponseWriter, r *http.Request) bool {
	for _, guesser := range s.roomCodeGuessers(r) {
		if s.guesses.roomCodes.blocked(guesser, s.now()) {
			http.Error(w, "tentativas demais com um código inválido; tente de novo em um minuto", http.StatusTooManyRequests)
			return false
		}
	}
	return true
}
