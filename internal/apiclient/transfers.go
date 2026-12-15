package apiclient

import (
	"context"
	"net/url"
)

// Transfer states, as the server names them.
const (
	TransferOpen      = "open"
	TransferClaimed   = "claimed"
	TransferAccepted  = "accepted"
	TransferDone      = "done"
	TransferCancelled = "cancelled"
	TransferFailed    = "failed"
	TransferExpired   = "expired"
	TransferVoided    = "voided"
)

// Transfer roles, as the server names them.
const (
	TransferSender   = "sender"
	TransferReceiver = "receiver"
)

// EventTransfers asks the client to read its transfers again.
const EventTransfers = "transfers"

// Pairing is how this device reaches the other side of an accepted transfer directly.
type Pairing struct {
	PubKey       string   `json:"pubkey"`
	Endpoint     string   `json:"endpoint,omitempty"`
	LANEndpoints []string `json:"lan_endpoints,omitempty"`
	Address      string   `json:"address"`
	PeerAddress  string   `json:"peer_address"`
	Secret       string   `json:"secret"`
}

// Transfer is a file transfer as this account sees it.
type Transfer struct {
	ID string `json:"id"`
	// Code is shown to the sender while the offer is open.
	Code         string   `json:"code,omitempty"`
	State        string   `json:"state"`
	Role         string   `json:"role"`
	PeerNickname string   `json:"peer_nickname,omitempty"`
	Files        int      `json:"files"`
	Bytes        int64    `json:"bytes"`
	ExpiresAt    string   `json:"expires_at"`
	Pairing      *Pairing `json:"pairing,omitempty"`
}

type createTransfer struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

type claimTransfer struct {
	Code string `json:"code"`
}

type closeTransfer struct {
	Outcome string `json:"outcome"`
}

type transferList struct {
	Transfers []Transfer `json:"transfers"`
}

func transferPath(id string) string { return "/v2/transfers/" + url.PathEscape(id) }

func (c *Client) CreateTransfer(ctx context.Context, files int, bytes int64) (Transfer, error) {
	var out Transfer
	err := c.do(ctx, "POST", "/v2/transfers", createTransfer{Files: files, Bytes: bytes}, &out)
	return out, err
}

func (c *Client) ClaimTransfer(ctx context.Context, code string) (Transfer, error) {
	var out Transfer
	err := c.do(ctx, "POST", "/v2/transfers/claim", claimTransfer{Code: code}, &out)
	return out, err
}

func (c *Client) AcceptTransfer(ctx context.Context, id string) (Transfer, error) {
	var out Transfer
	err := c.do(ctx, "POST", transferPath(id)+"/accept", nil, &out)
	return out, err
}

func (c *Client) Transfer(ctx context.Context, id string) (Transfer, error) {
	var out Transfer
	err := c.do(ctx, "GET", transferPath(id), nil, &out)
	return out, err
}

// CloseTransfer ends a transfer as done, cancelled (also declining one) or failed.
func (c *Client) CloseTransfer(ctx context.Context, id, outcome string) (Transfer, error) {
	var out Transfer
	err := c.do(ctx, "POST", transferPath(id)+"/close", closeTransfer{Outcome: outcome}, &out)
	return out, err
}

func (c *Client) Transfers(ctx context.Context) ([]Transfer, error) {
	var out transferList
	err := c.do(ctx, "GET", "/v2/transfers", nil, &out)
	return out.Transfers, err
}
