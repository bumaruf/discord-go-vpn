// Package rooms holds the rooms of v2: private networks where a group's members reach each
// other, each room a /24 of the rooms network on wg1, each member a fixed address in it.
package rooms

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// Network is the rooms' range on wg1. Room n is 10.20.n.0/24 for n from 1 to MaxRooms; the
// server holds 10.20.0.1, and 10.20.255.0/24 is left for the address the client's room DNS
// answers on.
var Network = netip.MustParsePrefix("10.20.0.0/16")

const (
	MaxRooms = 254
	// MaxHosts is the most members a room can hold: .1 to .253, with .254 left free.
	MaxHosts = 253

	DefaultMaxMembers = 8
	// DefaultRoomsPerAccount caps the rooms an account owns.
	DefaultRoomsPerAccount = 10

	maxNameLength = 40
	codeAlphabet  = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	codeLength    = 6
)

var (
	ErrNotFound     = errors.New("room not found")
	ErrNotOwner     = errors.New("only the owner can do this")
	ErrNotMember    = errors.New("not a member of the room")
	ErrInvalidName  = errors.New("invalid room name")
	ErrInvalidLimit = errors.New("invalid member limit")
	ErrFull         = errors.New("room full")
	ErrTooManyRooms = errors.New("too many rooms")
	// ErrNewOwnerTooManyRooms refuses a transfer that would take the new owner past its limit.
	ErrNewOwnerTooManyRooms = errors.New("the new owner has too many rooms")
	ErrNoFreeRoom           = errors.New("no free room network")
	ErrOwnerCantLeave       = errors.New("the owner must transfer or delete the room")
	// ErrNotAllowed: only admins create rooms on this server.
	ErrNotAllowed = errors.New("room creation is limited to admins")
	// ErrNoNickname keeps every member named.
	ErrNoNickname = errors.New("the account has no nickname")
	// ErrConflict means a concurrent write took the index, host or code; the caller retries.
	ErrConflict = errors.New("conflict")
)

type Room struct {
	ID         string
	Name       string
	Code       string
	OwnerID    string
	MaxMembers int
	Index      int
	CreatedAt  time.Time
}

// Subnet is the room's /24.
func (r Room) Subnet() netip.Prefix {
	return netip.PrefixFrom(netip.AddrFrom4([4]byte{10, 20, byte(r.Index), 0}), 24)
}

// Address is the member's address in the room.
func (r Room) Address(host int) netip.Addr {
	return netip.AddrFrom4([4]byte{10, 20, byte(r.Index), byte(host)})
}

type Member struct {
	RoomID    string
	AccountID string
	Nickname  string
	Host      int
	JoinedAt  time.Time
}

// RoomWithMembers is a room as its members see it.
type RoomWithMembers struct {
	Room
	Members []Member
}

// Store is what rooms read and write in the database.
type Store interface {
	// UsedIndexes returns the indexes of every room.
	UsedIndexes(ctx context.Context) ([]int, error)
	// InsertRoom returns ErrConflict when the index or the code is taken.
	InsertRoom(ctx context.Context, r Room) (Room, error)
	// FindRoom and FindRoomByCode return nil, nil when nothing matches.
	FindRoom(ctx context.Context, id string) (*Room, error)
	FindRoomByCode(ctx context.Context, code string) (*Room, error)
	UpdateRoom(ctx context.Context, r Room) error
	DeleteRoom(ctx context.Context, id string) error
	CountOwnedRooms(ctx context.Context, accountID string) (int, error)

	// Members returns the members of the rooms, by host within each.
	Members(ctx context.Context, roomIDs ...string) ([]Member, error)
	// InsertMember returns ErrConflict when the host is taken or the account is a member.
	InsertMember(ctx context.Context, m Member) error
	DeleteMember(ctx context.Context, roomID, accountID string) (bool, error)
	// RenameMember puts the account's new nickname in its memberships and its activity.
	RenameMember(ctx context.Context, accountID, nickname string) error
	// RoomsOf returns the rooms the account is a member of.
	RoomsOf(ctx context.Context, accountID string) ([]Room, error)
	// HostsOf returns the account's host in each of its rooms, by room id.
	HostsOf(ctx context.Context, accountID string) (map[string]int, error)
	// AllRooms returns every room, for the panel.
	AllRooms(ctx context.Context) ([]Room, error)

	AddEvent(ctx context.Context, e Event) error
	// RecentEvents returns the latest events of the rooms, newest first.
	RecentEvents(ctx context.Context, roomIDs []string, limit int) ([]Event, error)
}

// Network changes are what a membership change asks of the connected peers.
type Notifier interface {
	// Joined and Left are called after the database has the change, so the addresses of the
	// account's connected peer follow.
	Joined(accountID, roomID string)
	Left(accountID, roomID string)
}

// Policy holds the limits the panel sets.
type Policy struct {
	RoomsPerAccount   int
	DefaultMaxMembers int
	AdminsOnly        bool
}

func defaultPolicy(context.Context) Policy {
	return Policy{RoomsPerAccount: DefaultRoomsPerAccount, DefaultMaxMembers: DefaultMaxMembers}
}

type Options struct {
	Store    Store
	Policy   func(ctx context.Context) Policy // nil keeps the defaults
	Notifier Notifier                         // nil in tests that don't connect
	Broker   *Broker                          // nil when no app streams events
	Now      func() time.Time
	Random   io.Reader
}

type Service struct {
	// changing serializes what reads a room and then writes it, so two changes at once don't undo
	// each other and creations at once don't pass the owner's limit.
	changing sync.Mutex

	store    Store
	notifier Notifier
	broker   *Broker
	policy   func(ctx context.Context) Policy
	now      func() time.Time
	random   io.Reader
}

func New(o Options) *Service {
	if o.Policy == nil {
		o.Policy = defaultPolicy
	}
	return &Service{policy: o.Policy, store: o.Store, notifier: o.Notifier, broker: o.Broker, now: o.Now, random: o.Random}
}

// Account is who acts on the rooms.
type Account struct {
	ID       string
	Nickname string
	Admin    bool
}

const conflictRetries = 5

// Create makes a room owned by a, with a as its first member at .1.
func (s *Service) Create(ctx context.Context, a Account, name string, maxMembers int) (RoomWithMembers, error) {
	name, ok := cleanName(name)
	if !ok {
		return RoomWithMembers{}, ErrInvalidName
	}
	if a.Nickname == "" {
		return RoomWithMembers{}, ErrNoNickname
	}
	policy := s.policy(ctx)
	if policy.AdminsOnly && !a.Admin {
		return RoomWithMembers{}, ErrNotAllowed
	}
	if maxMembers == 0 {
		maxMembers = policy.DefaultMaxMembers
	}
	if maxMembers < 2 || maxMembers > MaxHosts {
		return RoomWithMembers{}, ErrInvalidLimit
	}
	s.changing.Lock()
	defer s.changing.Unlock()
	owned, err := s.store.CountOwnedRooms(ctx, a.ID)
	if err != nil {
		return RoomWithMembers{}, err
	}
	if owned >= policy.RoomsPerAccount {
		return RoomWithMembers{}, ErrTooManyRooms
	}

	var room Room
	for range conflictRetries {
		used, err := s.store.UsedIndexes(ctx)
		if err != nil {
			return RoomWithMembers{}, err
		}
		index := freeNumber(used, MaxRooms)
		if index == 0 {
			return RoomWithMembers{}, ErrNoFreeRoom
		}
		code, err := s.newCode()
		if err != nil {
			return RoomWithMembers{}, err
		}
		room, err = s.store.InsertRoom(ctx, Room{Name: name, Code: code, OwnerID: a.ID, MaxMembers: maxMembers, Index: index, CreatedAt: s.now()})
		if errors.Is(err, ErrConflict) {
			continue
		}
		if err != nil {
			return RoomWithMembers{}, err
		}
		break
	}
	if room.ID == "" {
		return RoomWithMembers{}, ErrConflict
	}

	m := Member{RoomID: room.ID, AccountID: a.ID, Nickname: a.Nickname, Host: 1, JoinedAt: s.now()}
	if err := s.store.InsertMember(ctx, m); err != nil {
		_ = s.store.DeleteRoom(ctx, room.ID)
		return RoomWithMembers{}, err
	}
	s.joined(a.ID, room.ID)
	s.record(ctx, Event{RoomID: room.ID, Kind: EventCreated, ActorID: a.ID, ActorNickname: a.Nickname}, []Member{m})
	return RoomWithMembers{Room: room, Members: []Member{m}}, nil
}

// Preview is what the join screen shows before joining.
type Preview struct {
	Room
	OwnerNickname string
	MemberCount   int
}

func (s *Service) Preview(ctx context.Context, code string) (Preview, error) {
	room, err := s.store.FindRoomByCode(ctx, NormalizeCode(code))
	if err != nil {
		return Preview{}, err
	}
	if room == nil {
		return Preview{}, ErrNotFound
	}
	members, err := s.store.Members(ctx, room.ID)
	if err != nil {
		return Preview{}, err
	}
	p := Preview{Room: *room, MemberCount: len(members)}
	for _, m := range members {
		if m.AccountID == room.OwnerID {
			p.OwnerNickname = m.Nickname
		}
	}
	return p, nil
}

// Join adds a to the room with this code, at the lowest free host. Joining a room a is
// already in just returns it.
func (s *Service) Join(ctx context.Context, a Account, code string) (RoomWithMembers, error) {
	// A kick changes the code: found by the old one before it, the room would let them back after.
	s.changing.Lock()
	defer s.changing.Unlock()
	room, err := s.store.FindRoomByCode(ctx, NormalizeCode(code))
	if err != nil {
		return RoomWithMembers{}, err
	}
	if room == nil {
		return RoomWithMembers{}, ErrNotFound
	}

	for range conflictRetries {
		members, err := s.store.Members(ctx, room.ID)
		if err != nil {
			return RoomWithMembers{}, err
		}
		if slices.ContainsFunc(members, func(m Member) bool { return m.AccountID == a.ID }) {
			return RoomWithMembers{Room: *room, Members: members}, nil
		}
		if a.Nickname == "" {
			return RoomWithMembers{}, ErrNoNickname
		}
		if len(members) >= room.MaxMembers {
			return RoomWithMembers{}, ErrFull
		}
		hosts := make([]int, len(members))
		for i, m := range members {
			hosts[i] = m.Host
		}
		m := Member{RoomID: room.ID, AccountID: a.ID, Nickname: a.Nickname, Host: freeNumber(hosts, MaxHosts), JoinedAt: s.now()}
		err = s.store.InsertMember(ctx, m)
		if errors.Is(err, ErrConflict) {
			continue
		}
		if err != nil {
			return RoomWithMembers{}, err
		}
		s.joined(a.ID, room.ID)
		members = append(members, m)
		s.record(ctx, Event{RoomID: room.ID, Kind: EventJoined, ActorID: a.ID, ActorNickname: a.Nickname}, members)
		return RoomWithMembers{Room: *room, Members: members}, nil
	}
	return RoomWithMembers{}, ErrConflict
}

// List returns a's rooms with their members, oldest first.
func (s *Service) List(ctx context.Context, accountID string) ([]RoomWithMembers, error) {
	rooms, err := s.store.RoomsOf(ctx, accountID)
	if err != nil {
		return nil, err
	}
	return s.withMembers(ctx, rooms)
}

// withMembers reads the members of all the rooms at once.
func (s *Service) withMembers(ctx context.Context, rooms []Room) ([]RoomWithMembers, error) {
	members, err := s.store.Members(ctx, roomIDs(rooms)...)
	if err != nil {
		return nil, err
	}
	byRoom := make(map[string][]Member, len(rooms))
	for _, m := range members {
		byRoom[m.RoomID] = append(byRoom[m.RoomID], m)
	}
	out := make([]RoomWithMembers, len(rooms))
	for i, r := range rooms {
		out[i] = RoomWithMembers{Room: r, Members: byRoom[r.ID]}
	}
	return out, nil
}

func roomIDs(rooms []Room) []string {
	ids := make([]string, len(rooms))
	for i, r := range rooms {
		ids[i] = r.ID
	}
	return ids
}

// All returns every room with its members, for the panel.
func (s *Service) All(ctx context.Context) ([]RoomWithMembers, error) {
	all, err := s.store.AllRooms(ctx)
	if err != nil {
		return nil, err
	}
	return s.withMembers(ctx, all)
}

// Get returns the room when a is a member of it.
func (s *Service) Get(ctx context.Context, accountID, roomID string) (RoomWithMembers, error) {
	room, members, err := s.memberView(ctx, accountID, roomID)
	if err != nil {
		return RoomWithMembers{}, err
	}
	return RoomWithMembers{Room: *room, Members: members}, nil
}

func (s *Service) Leave(ctx context.Context, accountID, roomID string) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	room, members, err := s.memberView(ctx, accountID, roomID)
	if err != nil {
		return err
	}
	if room.OwnerID == accountID {
		return ErrOwnerCantLeave
	}
	if err := s.removeMember(ctx, roomID, accountID); err != nil {
		return err
	}
	s.record(ctx, Event{RoomID: roomID, Kind: EventLeft, ActorID: accountID, ActorNickname: nicknameOf(members, accountID)}, members)
	return nil
}

// Kick removes a member and gives the room a new code, or they would come back with the one they
// know; only the owner can, and not themselves.
func (s *Service) Kick(ctx context.Context, ownerID, roomID, accountID string) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	room, members, err := s.owned(ctx, ownerID, roomID)
	if err != nil {
		return err
	}
	if accountID == room.OwnerID {
		return ErrOwnerCantLeave
	}
	if !slices.ContainsFunc(members, func(m Member) bool { return m.AccountID == accountID }) {
		return ErrNotMember
	}
	// Before the removal: failing here leaves the member in, to be kicked again.
	if err := s.changeCode(ctx, room); err != nil {
		return err
	}
	if err := s.removeMember(ctx, roomID, accountID); err != nil {
		return err
	}
	s.record(ctx, Event{
		RoomID: roomID, Kind: EventKicked,
		ActorID: ownerID, ActorNickname: nicknameOf(members, ownerID),
		TargetID: accountID, TargetNickname: nicknameOf(members, accountID),
	}, members)
	return nil
}

func (s *Service) removeMember(ctx context.Context, roomID, accountID string) error {
	removed, err := s.store.DeleteMember(ctx, roomID, accountID)
	if err != nil {
		return err
	}
	if !removed {
		return ErrNotMember
	}
	s.left(accountID, roomID)
	return nil
}

// RotateCode gives the room a new code; the old one stops working.
func (s *Service) RotateCode(ctx context.Context, ownerID, roomID string) (Room, error) {
	s.changing.Lock()
	defer s.changing.Unlock()
	room, members, err := s.owned(ctx, ownerID, roomID)
	if err != nil {
		return Room{}, err
	}
	if err := s.changeCode(ctx, room); err != nil {
		return Room{}, err
	}
	s.record(ctx, Event{RoomID: roomID, Kind: EventCodeRotated, ActorID: ownerID, ActorNickname: nicknameOf(members, ownerID)}, members)
	return *room, nil
}

// changeCode needs s.changing held.
func (s *Service) changeCode(ctx context.Context, room *Room) error {
	code, err := s.newCode()
	if err != nil {
		return err
	}
	room.Code = code
	return s.store.UpdateRoom(ctx, *room)
}

// Update renames the room or changes its limit; a zero or empty value keeps the current one.
func (s *Service) Update(ctx context.Context, ownerID, roomID, name string, maxMembers int) (Room, error) {
	s.changing.Lock()
	defer s.changing.Unlock()
	room, members, err := s.owned(ctx, ownerID, roomID)
	if err != nil {
		return Room{}, err
	}
	before := *room
	if name != "" {
		clean, ok := cleanName(name)
		if !ok {
			return Room{}, ErrInvalidName
		}
		room.Name = clean
	}
	if maxMembers != 0 {
		if maxMembers < 2 || maxMembers > MaxHosts || maxMembers < len(members) {
			return Room{}, ErrInvalidLimit
		}
		room.MaxMembers = maxMembers
	}
	if err := s.store.UpdateRoom(ctx, *room); err != nil {
		return Room{}, err
	}
	actor := Event{RoomID: roomID, ActorID: ownerID, ActorNickname: nicknameOf(members, ownerID)}
	if room.Name != before.Name {
		e := actor
		e.Kind, e.Detail = EventRenamed, room.Name
		s.record(ctx, e, members)
	}
	if room.MaxMembers != before.MaxMembers {
		e := actor
		e.Kind, e.Detail = EventLimit, limitDetail(room.MaxMembers)
		s.record(ctx, e, members)
	}
	return *room, nil
}

// Transfer makes another member the owner.
func (s *Service) Transfer(ctx context.Context, ownerID, roomID, accountID string) (Room, error) {
	s.changing.Lock()
	defer s.changing.Unlock()
	room, members, err := s.owned(ctx, ownerID, roomID)
	if err != nil {
		return Room{}, err
	}
	if !slices.ContainsFunc(members, func(m Member) bool { return m.AccountID == accountID }) {
		return Room{}, ErrNotMember
	}
	if accountID != ownerID {
		has, err := s.store.CountOwnedRooms(ctx, accountID)
		if err != nil {
			return Room{}, err
		}
		if has >= s.policy(ctx).RoomsPerAccount {
			return Room{}, ErrNewOwnerTooManyRooms
		}
	}
	room.OwnerID = accountID
	if err := s.store.UpdateRoom(ctx, *room); err != nil {
		return Room{}, err
	}
	s.record(ctx, Event{
		RoomID: roomID, Kind: EventTransferred,
		ActorID: ownerID, ActorNickname: nicknameOf(members, ownerID),
		TargetID: accountID, TargetNickname: nicknameOf(members, accountID),
	}, members)
	return *room, nil
}

// Delete removes the room and every membership in it.
func (s *Service) Delete(ctx context.Context, ownerID, roomID string) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	if _, _, err := s.owned(ctx, ownerID, roomID); err != nil {
		return err
	}
	return s.remove(ctx, roomID)
}

// ForceDelete removes a room whoever owns it, for the panel.
func (s *Service) ForceDelete(ctx context.Context, roomID string) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	return s.remove(ctx, roomID)
}

// remove needs s.changing held.
func (s *Service) remove(ctx context.Context, roomID string) error {
	room, err := s.store.FindRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if room == nil {
		return ErrNotFound
	}
	members, err := s.store.Members(ctx, roomID)
	if err != nil {
		return err
	}
	if err := s.store.DeleteRoom(ctx, roomID); err != nil {
		return err
	}
	for _, m := range members {
		s.left(m.AccountID, roomID)
	}
	s.signal(members)
	return nil
}

// Addresses returns the account's address in each of its rooms, with the rooms' subnets.
func (s *Service) Addresses(ctx context.Context, accountID string) ([]Membership, error) {
	rooms, err := s.store.RoomsOf(ctx, accountID)
	if err != nil {
		return nil, err
	}
	hosts, err := s.store.HostsOf(ctx, accountID)
	if err != nil {
		return nil, err
	}
	var out []Membership
	for _, r := range rooms {
		// A room joined or left between the two reads is in only one of them.
		if host, ok := hosts[r.ID]; ok {
			out = append(out, Membership{RoomID: r.ID, Address: r.Address(host), Subnet: r.Subnet()})
		}
	}
	return out, nil
}

// MemberIDs returns the accounts in any of the rooms.
func (s *Service) MemberIDs(ctx context.Context, roomIDs []string) ([]string, error) {
	members, err := s.store.Members(ctx, roomIDs...)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]struct{}, len(members))
	for _, m := range members {
		ids[m.AccountID] = struct{}{}
	}
	return slices.Collect(maps.Keys(ids)), nil
}

// Membership is the account's place in one room's network.
type Membership struct {
	RoomID  string       `json:"room_id"`
	Address netip.Addr   `json:"address"`
	Subnet  netip.Prefix `json:"subnet"`
}

func (s *Service) memberView(ctx context.Context, accountID, roomID string) (*Room, []Member, error) {
	room, err := s.store.FindRoom(ctx, roomID)
	if err != nil {
		return nil, nil, err
	}
	if room == nil {
		return nil, nil, ErrNotFound
	}
	members, err := s.store.Members(ctx, roomID)
	if err != nil {
		return nil, nil, err
	}
	if !slices.ContainsFunc(members, func(m Member) bool { return m.AccountID == accountID }) {
		// Not telling a stranger the room exists.
		return nil, nil, ErrNotFound
	}
	return room, members, nil
}

func (s *Service) owned(ctx context.Context, ownerID, roomID string) (*Room, []Member, error) {
	room, members, err := s.memberView(ctx, ownerID, roomID)
	if err != nil {
		return nil, nil, err
	}
	if room.OwnerID != ownerID {
		return nil, nil, ErrNotOwner
	}
	return room, members, nil
}

func (s *Service) joined(accountID, roomID string) {
	if s.notifier != nil {
		s.notifier.Joined(accountID, roomID)
	}
}

func (s *Service) left(accountID, roomID string) {
	if s.notifier != nil {
		s.notifier.Left(accountID, roomID)
	}
}

// newCode returns a code like K7Q4MX, from letters and digits that can't be misread.
func (s *Service) newCode() (string, error) {
	b := make([]byte, codeLength)
	if _, err := io.ReadFull(s.random, b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b), nil
}

// NormalizeCode accepts a code typed with a dash, spaces or in lower case.
func NormalizeCode(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		if r != '-' && r != ' ' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FormatCode shows a code as people read it: K7Q-4MX.
func FormatCode(code string) string {
	if len(code) != codeLength {
		return code
	}
	return fmt.Sprintf("%s-%s", code[:3], code[3:])
}

// freeNumber returns the lowest number from 1 to max not in used, or 0 when all are.
func freeNumber(used []int, max int) int {
	taken := make(map[int]bool, len(used))
	for _, n := range used {
		taken[n] = true
	}
	for n := 1; n <= max; n++ {
		if !taken[n] {
			return n
		}
	}
	return 0
}

func cleanName(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	count := 0
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
		count++
	}
	return name, count >= 1 && count <= maxNameLength
}
