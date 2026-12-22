package httpapi

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
)

const (
	// eventStreamDuration ends each stream so a session that was logged out doesn't keep one;
	// the app reconnects and is authenticated again.
	eventStreamDuration = 30 * time.Minute
	// eventKeepalive keeps proxies and NATs from dropping an idle stream.
	eventKeepalive = 25 * time.Second
	maxActivity    = 100
)

type roomPeersResponse struct {
	Peers []rooms.Peer `json:"peers"`
}

type activityEventJSON struct {
	ID             string `json:"id"`
	RoomID         string `json:"room_id"`
	RoomName       string `json:"room_name"`
	Kind           string `json:"kind"`
	ActorID        string `json:"actor_id"`
	ActorNickname  string `json:"actor_nickname"`
	TargetID       string `json:"target_id,omitempty"`
	TargetNickname string `json:"target_nickname,omitempty"`
	Detail         string `json:"detail,omitempty"`
	At             string `json:"at"`
}

type activityResponse struct {
	Events []activityEventJSON `json:"events"`
}

func (s *server) handleRoomPeers(w http.ResponseWriter, r *http.Request) {
	peers, err := s.roomConns.Peers(r.Context(), s.roomAccount(r).ID)
	if s.roomFailed(w, err) {
		return
	}
	respond(w, roomPeersResponse{Peers: peers})
}

func (s *server) handleActivity(w http.ResponseWriter, r *http.Request) {
	limit := rooms.DefaultActivity
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = min(n, maxActivity)
	}
	events, err := s.rooms.Activity(r.Context(), s.roomAccount(r).ID, limit)
	if s.roomFailed(w, err) {
		return
	}
	out := activityResponse{Events: make([]activityEventJSON, len(events))}
	for i, e := range events {
		out.Events[i] = activityEventJSON{
			ID: e.ID, RoomID: e.RoomID, RoomName: e.RoomName, Kind: string(e.Kind),
			ActorID: e.ActorID, ActorNickname: e.ActorNickname,
			TargetID: e.TargetID, TargetNickname: e.TargetNickname,
			Detail: e.Detail, At: e.At.UTC().Format(time.RFC3339),
		}
	}
	respond(w, out)
}

// handleEvents streams what changed for the account over SSE: "rooms", "transfers" and "account"
// ask the app to fetch those again; "peers" carries its connected room-mates, sent first on every stream.
func (s *server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok || s.roomEvents == nil {
		http.Error(w, "streaming não suportado", http.StatusInternalServerError)
		return
	}
	// The server's WriteTimeout would cut the stream; lift it for this connection only.
	if err := http.NewResponseController(w).SetWriteDeadline(time.Time{}); err != nil {
		log.Printf("events: removing the write deadline: %v", err)
	}
	accountID := s.roomAccount(r).ID
	sub, unsubscribe := s.roomEvents.Subscribe(accountID)
	defer unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	var lastPeers []byte
	sendPeers := func() bool {
		peers, err := s.roomConns.Peers(r.Context(), accountID)
		if err != nil {
			log.Printf("events: reading the peers of %s: %v", accountID, err)
			return true
		}
		body, err := json.Marshal(roomPeersResponse{Peers: peers})
		if err != nil || string(body) == string(lastPeers) {
			return err == nil
		}
		lastPeers = body
		return writeEvent(w, fl, "peers", body)
	}
	if !sendPeers() {
		return
	}

	limit := time.NewTimer(eventStreamDuration)
	defer limit.Stop()
	keepalive := time.NewTicker(eventKeepalive)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-limit.C:
			writeEvent(w, fl, "end", []byte(`{"reason":"reconnect"}`))
			return
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			fl.Flush()
		case _, open := <-sub.Ready:
			if !open {
				return
			}
			sig := sub.Take()
			if sig&rooms.SignalRooms != 0 && !writeEvent(w, fl, "rooms", []byte("{}")) {
				return
			}
			if sig&rooms.SignalTransfers != 0 && !writeEvent(w, fl, "transfers", []byte("{}")) {
				return
			}
			if sig&rooms.SignalAccount != 0 && !writeEvent(w, fl, "account", []byte("{}")) {
				return
			}
			if sig != 0 && !sendPeers() {
				return
			}
		}
	}
}

func writeEvent(w http.ResponseWriter, fl http.Flusher, name string, data []byte) bool {
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return false
	}
	fl.Flush()
	return true
}
