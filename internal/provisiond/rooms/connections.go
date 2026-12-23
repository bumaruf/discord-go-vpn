package rooms

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"maps"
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
	reapEvery = 30 * time.Second
	// endpointEvery is how often wg1 is read for the endpoints room-mates punch holes to.
	endpointEvery      = 2 * time.Second
	addressLookupLimit = 10 * time.Second
	maxLANEndpoints    = 8
)

var (
	ErrConnectionGone = errors.New("room connection gone")
	// ErrKeyTaken refuses a public key another account's connection holds: room-mates see
	// each other's keys, and taking one would move that peer's addresses or remove it.
	ErrKeyTaken = errors.New("public key held by another account")
)

// Peers is what the connections need from wg1.
type Peers interface {
	// SetPeer adds the peer or replaces its allowed IPs.
	SetPeer(publicKey string, allowed []netip.Prefix) error
	RemovePeer(publicKey string) error
	Dump() (map[string]wireguard.PeerStat, error)
}

// AddressSource answers which addresses an account holds in its rooms, and who is in them.
type AddressSource interface {
	Addresses(ctx context.Context, accountID string) ([]Membership, error)
	MemberIDs(ctx context.Context, roomIDs []string) ([]string, error)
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
	// Memberships holds every room of the account; the peer's allowed IPs come from RoomsOn.
	Memberships []Membership `json:"memberships"`
	// SwitchedOff holds the ids of the rooms turned off on this device, sorted.
	SwitchedOff []string `json:"switched_off,omitempty"`
	// P2P is off when the person turned direct connections off: the connection's endpoints
	// are then never shown to room-mates, and theirs aren't shown to it.
	P2P bool `json:"p2p"`
	// LANEndpoints are the device's private addresses with its WireGuard port, for room-mates
	// behind the same router.
	LANEndpoints []string `json:"lan_endpoints,omitempty"`
	// Endpoint is the address wg1 last heard the device from: its NAT's public mapping.
	Endpoint string `json:"endpoint,omitempty"`
	// Direct holds the public keys of the room-mates the app last reported a direct path to.
	Direct []string `json:"direct,omitempty"`
}

// RoomsOn returns the memberships whose room is turned on.
func (c Connection) RoomsOn() []Membership {
	var on []Membership
	for _, m := range c.Memberships {
		if !slices.Contains(c.SwitchedOff, m.RoomID) {
			on = append(on, m)
		}
	}
	return on
}

func (c Connection) roomIDsOn() map[string]bool {
	on := make(map[string]bool, len(c.Memberships))
	for _, m := range c.RoomsOn() {
		on[m.RoomID] = true
	}
	return on
}

func (c Connection) memberOf(roomID string) bool {
	return slices.ContainsFunc(c.Memberships, func(m Membership) bool { return m.RoomID == roomID })
}

// ConnectRequest is what a device asks for when it connects to its rooms.
type ConnectRequest struct {
	ID, AccountID, Label, PubKey string
	P2P                          bool
	LANEndpoints                 []string
	SwitchedOff                  []string
}

// RenewRequest is what a device sends to keep its connection.
type RenewRequest struct {
	ID, AccountID string
	// Direct holds the public keys of the room-mates the app reaches directly.
	Direct []string
	// SwitchedOff replaces the rooms turned off. Nil keeps them, as clients that don't know
	// the field need; empty turns every room on.
	SwitchedOff []string
}

// Peer is a room-mate's connection as the app needs it to reach them directly.
type Peer struct {
	AccountID    string       `json:"account_id"`
	PubKey       string       `json:"pubkey"`
	Addresses    []netip.Addr `json:"addresses"`
	Endpoint     string       `json:"endpoint,omitempty"`
	LANEndpoints []string     `json:"lan_endpoints,omitempty"`
}

// Connections holds the room connections in memory, like the lease registry does for wg0.
type Connections struct {
	wg     Peers
	now    func() time.Time
	source AddressSource
	broker *Broker

	// peers serializes adding and removing peers on wg1: a key checked as free is still free when
	// it is set, and a peer that just came back isn't removed for its old connection.
	peers sync.Mutex

	mu        sync.Mutex
	byID      map[string]*Connection
	byAccount map[string]string // account id -> connection id
	// changes counts each account's membership changes: addresses read before the last one are old.
	changes map[string]int
	// outdated holds the connected accounts whose addresses couldn't be refreshed.
	outdated map[string]bool
	// orphansFrom is when the apps of peers left by an earlier process have had time to connect.
	orphansFrom time.Time
}

func NewConnections(wg Peers, now func() time.Time) *Connections {
	return &Connections{
		wg: wg, now: now,
		byID: make(map[string]*Connection), byAccount: make(map[string]string),
		changes: make(map[string]int), outdated: make(map[string]bool),
		orphansFrom: now().Add(ConnectionTTL),
	}
}

// SetSource completes the wiring: the room service notifies the connections, which ask it back.
func (c *Connections) SetSource(s AddressSource) { c.source = s }

// SetBroker makes the connections tell room-mates' event streams when peers change.
func (c *Connections) SetBroker(b *Broker) { c.broker = b }

// Connect puts the device's peer on wg1 with the account's room addresses, replacing the
// account's previous connection.
func (c *Connections) Connect(ctx context.Context, req ConnectRequest) (Connection, error) {
	conn, replaced, err := c.connect(ctx, req)
	if err != nil {
		if replaced != nil {
			c.notifyMembers(*replaced, SignalRooms|SignalPeers)
		}
		return Connection{}, err
	}
	// A rooms signal makes a replaced device renew, find its connection gone and take over
	// again. So a takeover sends it only when a status changed, and never to the account
	// itself: otherwise accounts with two devices on would trade connections nonstop.
	switch {
	case replaced == nil:
		c.notifyMembers(conn, SignalRooms|SignalPeers)
	case slices.Equal(replaced.SwitchedOff, conn.SwitchedOff):
		c.notifyMembers(conn, SignalPeers)
	default:
		c.notifyMembers(conn, SignalRooms|SignalPeers, conn.AccountID)
		c.broker.Notify(SignalPeers, conn.AccountID)
	}
	return conn, nil
}

// connect also returns the account's previous connection, dropped even when the new one fails.
func (c *Connections) connect(ctx context.Context, req ConnectRequest) (_ Connection, replaced *Connection, _ error) {
	memberships, change, err := c.readAddresses(ctx, req.AccountID)
	if err != nil {
		return Connection{}, nil, err
	}
	c.peers.Lock()
	defer c.peers.Unlock()
	if c.keyHeldByOther(req.PubKey, req.AccountID) {
		return Connection{}, nil, ErrKeyTaken
	}
	replaced, ok := c.takeAccount(req.AccountID)
	if ok && replaced.PubKey != req.PubKey {
		c.removePeer(replaced.PubKey)
	}

	now := c.now()
	conn := &Connection{
		ID: req.ID, AccountID: req.AccountID, Label: req.Label, PubKey: req.PubKey,
		Since: now, ExpiresAt: now.Add(ConnectionTTL), Memberships: memberships,
		P2P: req.P2P, LANEndpoints: CleanLANEndpoints(req.LANEndpoints),
		SwitchedOff: ownRooms(memberships, req.SwitchedOff),
	}
	if err := c.wg.SetPeer(req.PubKey, allowedIPs(conn.RoomsOn())); err != nil {
		// With the key of the connection it replaces, the old peer is still there.
		c.removePeer(req.PubKey)
		return Connection{}, replaced, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.byID[req.ID] = conn
	c.byAccount[req.AccountID] = req.ID
	if c.changes[req.AccountID] != change {
		go c.Refresh(req.AccountID)
	}
	return *conn, replaced, nil
}

// Renew extends the connection, turns rooms on and off, records the room-mates the app
// reaches directly, and returns the connection as it stands, so the app picks up rooms joined
// or left since.
func (c *Connections) Renew(req RenewRequest) (Connection, error) {
	conn, switched, err := c.renew(req)
	if err != nil {
		return Connection{}, err
	}
	// Members' apps renew when told, so telling them about every renewal would never end.
	if switched {
		c.notifyMembers(conn, SignalRooms|SignalPeers)
	}
	return conn, nil
}

func (c *Connections) renew(req RenewRequest) (_ Connection, switched bool, _ error) {
	current, ok := c.Get(req.AccountID)
	if !ok || current.ID != req.ID {
		return Connection{}, false, ErrConnectionGone
	}
	if slices.ContainsFunc(req.SwitchedOff, func(id string) bool { return !current.memberOf(id) }) {
		// The background refresh may still be behind a room joined a moment ago.
		c.Refresh(req.AccountID)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	conn, ok := c.byID[req.ID]
	if !ok {
		return Connection{}, false, ErrConnectionGone
	}
	if req.SwitchedOff != nil {
		off := ownRooms(conn.Memberships, req.SwitchedOff)
		if switched = !slices.Equal(off, conn.SwitchedOff); switched {
			if err := c.setRooms(conn, conn.Memberships, off); err != nil {
				return Connection{}, false, err
			}
		}
	}
	conn.ExpiresAt = c.now().Add(ConnectionTTL)
	conn.Direct = c.knownMates(conn, req.Direct)
	return *conn, switched, nil
}

// setRooms moves conn to these rooms, on wg1 first; the caller holds c.mu.
func (c *Connections) setRooms(conn *Connection, memberships []Membership, switchedOff []string) error {
	next := *conn
	next.Memberships, next.SwitchedOff = memberships, ownRooms(memberships, switchedOff)
	if err := c.wg.SetPeer(conn.PubKey, allowedIPs(next.RoomsOn())); err != nil {
		return err
	}
	*conn = next
	return nil
}

// Presence says how the account shows to the members of a room: online when it can be
// reached there, switched off when it is connected with that room turned off.
func (c *Connections) Presence(accountID, roomID string) (online, switchedOff bool) {
	conn, connected := c.Get(accountID)
	if !connected {
		return false, false
	}
	switchedOff = slices.Contains(conn.SwitchedOff, roomID)
	return !switchedOff, switchedOff
}

func (c *Connections) Disconnect(id, accountID string) {
	c.end(func(conn *Connection) bool { return conn.ID == id && conn.AccountID == accountID })
}

// DisconnectAccount drops the account's connection, for a suspension.
func (c *Connections) DisconnectAccount(accountID string) {
	c.end(func(conn *Connection) bool { return conn.AccountID == accountID })
}

// end drops the matching connections and tells their room-mates.
func (c *Connections) end(match func(*Connection) bool) {
	c.peers.Lock()
	c.mu.Lock()
	var ended []*Connection
	for _, conn := range c.byID {
		if match(conn) {
			c.forget(conn)
			ended = append(ended, conn)
		}
	}
	c.mu.Unlock()
	for _, conn := range ended {
		c.removePeer(conn.PubKey)
	}
	c.peers.Unlock()
	for _, conn := range ended {
		c.notifyMembers(*conn, SignalRooms|SignalPeers)
	}
}

// Peers returns the connected room-mates of the account, each with the addresses it holds in
// the rooms they share and both have on. Endpoints are left out unless both sides allow direct connections.
func (c *Connections) Peers(ctx context.Context, accountID string) ([]Peer, error) {
	own, connected := c.Get(accountID)
	if !connected {
		// An account whose app isn't connected still sees who is online.
		memberships, err := c.source.Addresses(ctx, accountID)
		if err != nil {
			return nil, err
		}
		own.Memberships = memberships
	}
	on := own.roomIDsOn()

	c.mu.Lock()
	defer c.mu.Unlock()
	out := []Peer{}
	for _, conn := range c.byID {
		if conn.AccountID == accountID {
			continue
		}
		var addresses []netip.Addr
		for _, m := range conn.RoomsOn() {
			if on[m.RoomID] {
				addresses = append(addresses, m.Address)
			}
		}
		if len(addresses) == 0 {
			continue
		}
		p := Peer{AccountID: conn.AccountID, PubKey: conn.PubKey, Addresses: addresses}
		if own.P2P && conn.P2P {
			p.Endpoint = conn.Endpoint
			p.LANEndpoints = conn.LANEndpoints
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b Peer) int { return a.Addresses[0].Compare(b.Addresses[0]) })
	return out, nil
}

// Stats counts the connections and the direct paths between them, for the panel.
func (c *Connections) Stats() (connections, directPaths int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, conn := range c.byID {
		directPaths += len(conn.Direct)
	}
	return len(c.byID), directPaths
}

// Joined reads the account's addresses in the background, so the request that joined doesn't wait
// on wg. Joining a room again starts with it on, even when that read fails or is late.
func (c *Connections) Joined(accountID, roomID string) {
	c.membershipChanged(accountID, func(conn *Connection) {
		conn.SwitchedOff = slices.DeleteFunc(slices.Clone(conn.SwitchedOff), func(id string) bool { return id == roomID })
	})
}

// Left closes the room to the account's device before it returns, whatever the database answers
// next.
func (c *Connections) Left(accountID, roomID string) {
	c.membershipChanged(accountID, func(conn *Connection) {
		if conn.memberOf(roomID) {
			c.setMemberships(conn, slices.DeleteFunc(slices.Clone(conn.Memberships), func(m Membership) bool { return m.RoomID == roomID }))
		}
	})
}

func (c *Connections) membershipChanged(accountID string, apply func(*Connection)) {
	c.mu.Lock()
	c.changes[accountID]++
	if conn, ok := c.byID[c.byAccount[accountID]]; ok {
		apply(conn)
	}
	c.mu.Unlock()
	go c.Refresh(accountID)
}

// readAddresses also returns the account's change count from before the read.
func (c *Connections) readAddresses(ctx context.Context, accountID string) (_ []Membership, change int, _ error) {
	c.mu.Lock()
	change = c.changes[accountID]
	c.mu.Unlock()
	memberships, err := c.source.Addresses(ctx, accountID)
	return memberships, change, err
}

// Refresh sets the account's peer to its current room addresses, keeping off the rooms turned
// off.
func (c *Connections) Refresh(accountID string) { _ = c.refresh(accountID) }

// refresh returns an error only when the database didn't answer.
func (c *Connections) refresh(accountID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), addressLookupLimit)
	defer cancel()
	memberships, change, err := c.readAddresses(ctx, accountID)

	c.mu.Lock()
	defer c.mu.Unlock()
	conn, ok := c.byID[c.byAccount[accountID]]
	if !ok {
		return nil
	}
	if err != nil {
		log.Printf("rooms: reading the addresses of %s: %v", accountID, err)
		c.outdated[accountID] = true
		return err
	}
	// A change during the read has its own refresh coming.
	if c.changes[accountID] == change {
		c.setMemberships(conn, memberships)
	}
	return nil
}

// RetryRefreshes refreshes the accounts whose last refresh failed, until the database fails again:
// Run waits for it.
func (c *Connections) RetryRefreshes() {
	c.mu.Lock()
	accounts := slices.Collect(maps.Keys(c.outdated))
	c.mu.Unlock()
	for _, id := range accounts {
		if c.refresh(id) != nil {
			return
		}
	}
}

// setMemberships moves conn to these rooms and tells its account and room-mates; on a failure
// the account stays outdated. The caller holds c.mu.
func (c *Connections) setMemberships(conn *Connection, memberships []Membership) {
	before, had := c.roomMates(conn), conn.Memberships
	if err := c.setRooms(conn, memberships, conn.SwitchedOff); err != nil {
		log.Printf("rooms: updating the peer of %s: %v", wireguard.ShortKey(conn.PubKey), err)
		c.outdated[conn.AccountID] = true
		return
	}
	delete(c.outdated, conn.AccountID)
	c.broker.Notify(SignalPeers, append(before, c.roomMates(conn)...)...)
	c.broker.Notify(SignalPeers, conn.AccountID)
	if !slices.Equal(had, memberships) {
		// The device may have renewed before this, and been given the addresses from before.
		c.broker.Notify(SignalRooms, conn.AccountID)
	}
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

// Run drops expired connections and follows the devices' endpoints until ctx ends.
func (c *Connections) Run(ctx context.Context) {
	reap := time.NewTicker(reapEvery)
	defer reap.Stop()
	endpoints := time.NewTicker(endpointEvery)
	defer endpoints.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-reap.C:
			c.ExpireStale()
			c.RetryRefreshes()
			c.RemoveOrphans()
		case <-endpoints.C:
			c.UpdateEndpoints()
		}
	}
}

func (c *Connections) ExpireStale() {
	now := c.now()
	c.end(func(conn *Connection) bool { return !now.Before(conn.ExpiresAt) })
}

// RemoveOrphans removes the peers of wg1 that no connection holds, left by a crash or a failed
// removal: such a peer would keep its rooms through any kick or suspension.
func (c *Connections) RemoveOrphans() {
	if c.now().Before(c.orphansFrom) {
		return
	}
	c.peers.Lock()
	defer c.peers.Unlock()
	onInterface, err := c.wg.Dump()
	if err != nil {
		log.Printf("rooms: reading wg1: %v", err)
		return
	}
	for _, conn := range c.All() {
		delete(onInterface, conn.PubKey)
	}
	for key := range onInterface {
		log.Printf("rooms: removing orphan peer %s", wireguard.ShortKey(key))
		c.removePeer(key)
	}
}

// UpdateEndpoints reads where wg1 hears each device from, and tells room-mates when a
// device's NAT mapping moved, since that's the address they punch to.
func (c *Connections) UpdateEndpoints() {
	dump, err := c.wg.Dump()
	if err != nil {
		log.Printf("rooms: reading wg1: %v", err)
		return
	}
	c.mu.Lock()
	var mates []string
	for _, conn := range c.byID {
		endpoint := ""
		if stat, ok := dump[conn.PubKey]; ok && stat.Endpoint != "(none)" {
			endpoint = stat.Endpoint
		}
		if endpoint == conn.Endpoint {
			continue
		}
		conn.Endpoint = endpoint
		if conn.P2P {
			mates = append(mates, c.roomMates(conn)...)
		}
	}
	c.mu.Unlock()
	c.broker.Notify(SignalPeers, mates...)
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

func (c *Connections) keyHeldByOther(pubKey, accountID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.keyTaken(pubKey, accountID)
}

// keyTaken needs c.mu held.
func (c *Connections) keyTaken(pubKey, accountID string) bool {
	for _, conn := range c.byID {
		if conn.PubKey == pubKey && conn.AccountID != accountID {
			return true
		}
	}
	return false
}

// notifyMembers tells every member of conn's rooms, connected or not, that its status there
// changed, leaving out the accounts in except.
func (c *Connections) notifyMembers(conn Connection, sig Signal, except ...string) {
	if c.broker == nil || len(conn.Memberships) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), addressLookupLimit)
	defer cancel()
	ids := make([]string, len(conn.Memberships))
	for i, m := range conn.Memberships {
		ids[i] = m.RoomID
	}
	members, err := c.source.MemberIDs(ctx, ids)
	if err != nil {
		log.Printf("rooms: reading who to tell about a connection: %v", err)
		return
	}
	c.broker.Notify(sig, slices.DeleteFunc(members, func(id string) bool { return slices.Contains(except, id) })...)
}

// roomMates returns the accounts connected with a room on that conn has on too; the caller
// holds c.mu.
func (c *Connections) roomMates(conn *Connection) []string {
	on := conn.roomIDsOn()
	var out []string
	for _, other := range c.byID {
		if other.AccountID != conn.AccountID && slices.ContainsFunc(other.RoomsOn(), func(m Membership) bool { return on[m.RoomID] }) {
			out = append(out, other.AccountID)
		}
	}
	return out
}

// knownMates keeps the keys that belong to conn's connected room-mates; the caller holds c.mu.
func (c *Connections) knownMates(conn *Connection, keys []string) []string {
	mates := map[string]bool{}
	for _, id := range c.roomMates(conn) {
		mates[c.byID[c.byAccount[id]].PubKey] = true
	}
	var out []string
	for _, k := range keys {
		if mates[k] && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// CleanLANEndpoints keeps up to eight private address:port pairs; anything else could point
// room-mates' apps at someone else's network, or at the rooms' own.
func CleanLANEndpoints(raw []string) []string {
	var out []string
	for _, s := range raw {
		ap, err := netip.ParseAddrPort(s)
		if err != nil || ap.Port() == 0 || !ap.Addr().Is4() || !ap.Addr().IsPrivate() || Network.Contains(ap.Addr()) || slices.Contains(out, ap.String()) {
			continue
		}
		out = append(out, ap.String())
		if len(out) == maxLANEndpoints {
			break
		}
	}
	return out
}

// forget drops conn from the maps; the caller holds c.mu.
func (c *Connections) forget(conn *Connection) {
	delete(c.byID, conn.ID)
	delete(c.outdated, conn.AccountID)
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
		if c.keyTaken(conn.PubKey, conn.AccountID) {
			continue
		}
		conn := conn
		c.byID[conn.ID] = &conn
		c.byAccount[conn.AccountID] = conn.ID
		// A change just before the restart may not have reached the saved memberships.
		c.outdated[conn.AccountID] = true
		n++
	}
	return n, nil
}

// ownRooms returns the ids that are rooms in memberships, sorted, dropping the others.
func ownRooms(memberships []Membership, ids []string) []string {
	var out []string
	for _, m := range memberships {
		if slices.Contains(ids, m.RoomID) {
			out = append(out, m.RoomID)
		}
	}
	slices.Sort(out)
	return out
}

func allowedIPs(memberships []Membership) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(memberships))
	for _, m := range memberships {
		out = append(out, netip.PrefixFrom(m.Address, 32))
	}
	slices.SortFunc(out, func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) })
	return out
}
