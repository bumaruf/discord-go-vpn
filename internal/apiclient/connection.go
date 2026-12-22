package apiclient

import (
	"bufio"
	"context"
	"net/http"
	"strings"
)

// ConnectRequest opens this device's room connection. LANEndpoints are the
// device's private addresses, for members on the same network. SwitchedOff lists the ids of
// the rooms turned off on this device.
type ConnectRequest struct {
	PubKey       string   `json:"pubkey"`
	Label        string   `json:"label"`
	P2P          bool     `json:"p2p"`
	LANEndpoints []string `json:"lan_endpoints"`
	SwitchedOff  []string `json:"switched_off,omitzero"`
}

// Networks are the device's /32 in each of its rooms turned on and those rooms' /24.
type Networks struct {
	Addresses []string `json:"addresses"`
	Routes    []string `json:"routes"`
}

type Connection struct {
	ID string `json:"id"`
	Networks
	ServerPubKey string `json:"server_pubkey"`
	Endpoint     string `json:"endpoint"`
	TTLSeconds   int    `json:"ttl_seconds"`
}

// RenewRequest lists, in Direct, the members reached without the relay. SwitchedOff
// replaces the rooms turned off: nil keeps them, empty turns every room on.
type RenewRequest struct {
	ID          string   `json:"id"`
	Direct      []string `json:"direct"`
	SwitchedOff []string `json:"switched_off,omitzero"`
}

type Renewal struct {
	Networks
	TTLSeconds int `json:"ttl_seconds"`
}

type closeRequest struct {
	ID string `json:"id"`
}

// Peer is another member's device, with the addresses to try reaching it directly.
type Peer struct {
	AccountID    string   `json:"account_id"`
	PubKey       string   `json:"pubkey"`
	Addresses    []string `json:"addresses"`
	Endpoint     string   `json:"endpoint,omitempty"`
	LANEndpoints []string `json:"lan_endpoints,omitempty"`
}

type peerList struct {
	Peers []Peer `json:"peers"`
}

func (c *Client) Connect(ctx context.Context, req ConnectRequest) (Connection, error) {
	var out Connection
	err := c.do(ctx, "POST", "/v2/rooms/connection", req, &out)
	return out, err
}

// Renew keeps the connection; a 410 means it expired or another device took it over.
func (c *Client) Renew(ctx context.Context, req RenewRequest) (Renewal, error) {
	var out Renewal
	err := c.do(ctx, "POST", "/v2/rooms/connection/renew", req, &out)
	return out, err
}

func (c *Client) CloseConnection(ctx context.Context, id string) error {
	return c.do(ctx, "POST", "/v2/rooms/connection/close", closeRequest{ID: id}, nil)
}

func (c *Client) Peers(ctx context.Context) ([]Peer, error) {
	var out peerList
	err := c.do(ctx, "GET", "/v2/rooms/peers", nil, &out)
	return out.Peers, err
}

// Server-sent event names.
const (
	EventPeers = "peers"
	EventRooms = "rooms"
	// EventAccount says the account changed, as its nickname from another device.
	EventAccount = "account"
	// EventEnd asks the client to reconnect to the stream.
	EventEnd = "end"
	// EventOpen is Events' own, never the server's: the stream is open, so a change from
	// now on comes as an event, and a reader that reads the state then misses none.
	EventOpen = "open"
)

// Events follows /v2/events, calling fn with each event's name and data, until
// the stream ends, fails or ctx is done. The server closes it every 30 minutes,
// so callers reconnect.
func (c *Client) Events(ctx context.Context, fn func(name string, data []byte)) error {
	req, err := c.request(ctx, "GET", "/v2/events", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	// The stream outlives any request timeout; ctx ends it.
	resp, err := (&http.Client{Transport: c.httpClient().Transport}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := checkStatus(resp); err != nil {
		return err
	}
	fn(EventOpen, nil)

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64<<10), maxReplyBody)
	var name string
	var data []string
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if name != "" {
				fn(name, []byte(strings.Join(data, "\n")))
				if name == EventEnd {
					return nil
				}
			}
			name, data = "", nil
		case strings.HasPrefix(line, "event:"):
			name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	return scanner.Err()
}
