package rooms

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/netip"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/wireguard"
)

// ConnectionTTL matches the Discord lease's: the app renews every minute.
const ConnectionTTL = 3 * time.Minute

const (
	reapEvery          = 30 * time.Second
	addressLookupLimit = 10 * time.Second
)

var ErrConnectionGone = errors.New("room connection gone")

// Peers is what the connections need from wg1.
type Peers interface {
	// SetPeer adds the peer or replaces its allowed IPs.
	SetPeer(publicKey string, allowed []netip.Prefix) error
	RemovePeer(publicKey string) error
	Dump() (map[string]wireguard.PeerStat, error)
}

// AddressSource answers which addresses an account holds in its rooms.
type AddressSource interface {
	Addresses(ctx context.Context, accountID string) ([]Membership, error)
}

// Connection is a device's peer on wg1. An account has at most one: an address can only
// belong to one peer, so a new connection takes over from the old one.
type Connection struct {
	ID        string    `json:"id"`
	AccountID string    `json:"account_id"`
	Label     string    `json:"label"`
	PubKey    string    `json:"pubkey"`
	Since     time.Time `json:"since"`
	ExpiresAt time.Time `json:"expires_at"`
	// Memberships is what the peer's allowed IPs were last set from.
	Memberships []Membership `json:"memberships"`
}

// Connections holds the room connections in memory, like the lease registry does for wg0.
type Connections struct {
	wg     Peers
	now    func() time.Time
	source AddressSource

	mu        sync.Mutex
	byID      map[string]*Connection
	byAccount map[string]string // account id -> connection id
}

func NewConnections(wg Peers, now func() time.Time) *Connections {
	return &Connections{wg: wg, now: now, byID: make(map[string]*Connection), byAccount: make(map[string]string)}
}

// SetSource completes the wiring: the room service notifies the connections, which ask it back.
func (c *Connections) SetSource(s AddressSource) { c.source = s }

// Connect puts the device's peer on wg1 with the account's room addresses, replacing the
// account's previous connection.
func (c *Connections) Connect(ctx context.Context, id, accountID, label, pubKey string) (Connection, error) {
	memberships, err := c.source.Addresses(ctx, accountID)
	if err != nil {
		return Connection{}, err
	}
	if old, ok := c.takeAccount(accountID); ok && old.PubKey != pubKey {
		c.removePeer(old.PubKey)
	}
	if err := c.wg.SetPeer(pubKey, allowedIPs(memberships)); err != nil {
		return Connection{}, err
	}

	now := c.now()
	conn := &Connection{ID: id, AccountID: accountID, Label: label, PubKey: pubKey, Since: now, ExpiresAt: now.Add(ConnectionTTL), Memberships: memberships}
	c.mu.Lock()
	c.byID[id] = conn
	c.byAccount[accountID] = id
	c.mu.Unlock()
	return *conn, nil
}

// Renew extends the connection and returns it as it stands, so the app picks up rooms joined
// or left since.
func (c *Connections) Renew(id, accountID string) (Connection, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	conn, ok := c.byID[id]
	if !ok || conn.AccountID != accountID {
		return Connection{}, ErrConnectionGone
	}
	conn.ExpiresAt = c.now().Add(ConnectionTTL)
	return *conn, nil
}

func (c *Connections) Disconnect(id, accountID string) {
	c.mu.Lock()
	conn, ok := c.byID[id]
	if !ok || conn.AccountID != accountID {
		c.mu.Unlock()
		return
	}
	c.forget(conn)
	c.mu.Unlock()
	c.removePeer(conn.PubKey)
}

// DisconnectAccount drops the account's connection, for a suspension.
func (c *Connections) DisconnectAccount(accountID string) {
	if conn, ok := c.takeAccount(accountID); ok {
		c.removePeer(conn.PubKey)
	}
}

// MembershipChanged recomputes the account's addresses in the background, so the room
// request that changed them doesn't wait on wg.
func (c *Connections) MembershipChanged(accountID string) {
	go c.Refresh(accountID)
}

// Refresh sets the account's peer to its current room addresses.
func (c *Connections) Refresh(accountID string) {
	ctx, cancel := context.WithTimeout(context.Background(), addressLookupLimit)
	defer cancel()
	memberships, err := c.source.Addresses(ctx, accountID)
	if err != nil {
		log.Printf("rooms: reading the addresses of %s: %v", accountID, err)
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	id, ok := c.byAccount[accountID]
	if !ok {
		return
	}
	conn := c.byID[id]
	if err := c.wg.SetPeer(conn.PubKey, allowedIPs(memberships)); err != nil {
		log.Printf("rooms: updating the peer of %s: %v", wireguard.ShortKey(conn.PubKey), err)
		return
	}
	conn.Memberships = memberships
}

// Get returns the account's connection, if it has one.
func (c *Connections) Get(accountID string) (Connection, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id, ok := c.byAccount[accountID]
	if !ok {
		return Connection{}, false
	}
	return *c.byID[id], true
}

// All returns a copy of the connections.
func (c *Connections) All() []Connection {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Connection, 0, len(c.byID))
	for _, conn := range c.byID {
		out = append(out, *conn)
	}
	return out
}

// Reaper drops expired connections until ctx ends.
func (c *Connections) Reaper(ctx context.Context) {
	ticker := time.NewTicker(reapEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.ExpireStale()
		}
	}
}

func (c *Connections) ExpireStale() {
	now := c.now()
	c.mu.Lock()
	var expired []*Connection
	for _, conn := range c.byID {
		if !now.Before(conn.ExpiresAt) {
			c.forget(conn)
			expired = append(expired, conn)
		}
	}
	c.mu.Unlock()
	for _, conn := range expired {
		c.removePeer(conn.PubKey)
	}
}

func (c *Connections) takeAccount(accountID string) (*Connection, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id, ok := c.byAccount[accountID]
	if !ok {
		return nil, false
	}
	conn := c.byID[id]
	c.forget(conn)
	return conn, true
}

// forget drops conn from the maps; the caller holds c.mu.
func (c *Connections) forget(conn *Connection) {
	delete(c.byID, conn.ID)
	if c.byAccount[conn.AccountID] == conn.ID {
		delete(c.byAccount, conn.AccountID)
	}
}

func (c *Connections) removePeer(pubKey string) {
	if err := c.wg.RemovePeer(pubKey); err != nil {
		log.Printf("rooms: removing peer %s: %v", wireguard.ShortKey(pubKey), err)
	}
}

// Save writes the connections to path, so a restart keeps everyone connected.
func (c *Connections) Save(path string) error {
	data, err := json.Marshal(c.All())
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Restore adopts the unexpired saved connections whose peer is still on wg1, and removes the
// file so an old snapshot is never read twice.
func (c *Connections) Restore(path string) (int, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer os.Remove(path)

	var saved []Connection
	if err := json.Unmarshal(data, &saved); err != nil {
		return 0, err
	}
	peers, err := c.wg.Dump()
	if err != nil {
		return 0, err
	}

	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, conn := range saved {
		if _, onInterface := peers[conn.PubKey]; !onInterface || !now.Before(conn.ExpiresAt) || conn.ExpiresAt.After(now.Add(ConnectionTTL)) {
			continue
		}
		conn := conn
		c.byID[conn.ID] = &conn
		c.byAccount[conn.AccountID] = conn.ID
		n++
	}
	return n, nil
}

func allowedIPs(memberships []Membership) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(memberships))
	for _, m := range memberships {
		out = append(out, netip.PrefixFrom(m.Address, 32))
	}
	slices.SortFunc(out, func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) })
	return out
}
