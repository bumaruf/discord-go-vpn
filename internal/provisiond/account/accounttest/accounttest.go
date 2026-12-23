// Package accounttest is an in-memory account.Store for tests.
package accounttest

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/roomname"
)

type Invite struct {
	ID         string
	Key        string
	Label      string
	Revoked    bool
	ExpiresAt  time.Time // zero means no expiry
	MaxSignups int       // 0 means no cap
	Signups    int
}

type Store struct {
	mu       sync.Mutex
	nextID   int
	Accounts map[string]*account.Account
	Invites  map[string]*Invite // by access key
	Requests map[string]*account.Request
	Sessions map[string]*account.Session // by token hash
	Revoked  map[string]bool
	LoginQRs map[string]*account.LoginQR // by code hash
	Err      error                       // returned by every call when set
}

func New() *Store {
	return &Store{
		Accounts: make(map[string]*account.Account),
		Invites:  make(map[string]*Invite),
		Requests: make(map[string]*account.Request),
		Sessions: make(map[string]*account.Session),
		Revoked:  make(map[string]bool),
		LoginQRs: make(map[string]*account.LoginQR),
	}
}

// AddInvite registers an invite with id "invite-<key>".
func (s *Store) AddInvite(inv Invite) *Invite {
	s.mu.Lock()
	defer s.mu.Unlock()
	if inv.ID == "" {
		inv.ID = "invite-" + inv.Key
	}
	s.Invites[inv.Key] = &inv
	return &inv
}

// AddAccount stores an active user account unless a is more specific, and returns it.
func (s *Store) AddAccount(a account.Account) account.Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.ID == "" {
		a.ID = s.id()
	}
	if a.Role == "" {
		a.Role = account.RoleUser
	}
	if a.Status == "" {
		a.Status = account.StatusActive
	}
	s.Accounts[a.ID] = &a
	return a
}

func (s *Store) id() string {
	s.nextID++
	return "acc" + strconv.Itoa(s.nextID)
}

func (s *Store) FindAccountByEmail(_ context.Context, email string) (*account.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	for _, a := range s.Accounts {
		if a.Email == email {
			c := *a
			return &c, nil
		}
	}
	return nil, nil
}

func (s *Store) FindAccount(_ context.Context, id string) (*account.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	if a, ok := s.Accounts[id]; ok {
		c := *a
		return &c, nil
	}
	return nil, nil
}

func (s *Store) FindSignupInvite(_ context.Context, key string, now time.Time) (*account.SignupInvite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	return signupInvite(s.Invites[key], now), nil
}

func (s *Store) FindSignupInviteByID(_ context.Context, id string, now time.Time) (*account.SignupInvite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	return signupInvite(s.inviteByID(id), now), nil
}

func signupInvite(inv *Invite, now time.Time) *account.SignupInvite {
	if inv == nil || !usable(inv, now) {
		return nil
	}
	return &account.SignupInvite{ID: inv.ID, Label: inv.Label}
}

func (s *Store) inviteByID(id string) *Invite {
	for _, inv := range s.Invites {
		if inv.ID == id {
			return inv
		}
	}
	return nil
}

func usable(inv *Invite, now time.Time) bool {
	return !inv.Revoked &&
		(inv.ExpiresAt.IsZero() || now.Before(inv.ExpiresAt)) &&
		(inv.MaxSignups == 0 || inv.Signups < inv.MaxSignups)
}

func (s *Store) CreateAccount(_ context.Context, n account.NewAccount) (account.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return account.Account{}, s.Err
	}
	for _, a := range s.Accounts {
		if a.Email == n.Email {
			return account.Account{}, account.ErrEmailTaken
		}
	}
	if s.holder(n.Nickname) != "" {
		return account.Account{}, account.ErrNicknameTaken
	}
	if n.InviteID != "" {
		inv := s.inviteByID(n.InviteID)
		if inv == nil || !usable(inv, n.CreatedAt) {
			return account.Account{}, account.ErrInvalidInvite
		}
		inv.Signups++
	}
	a := account.Account{ID: s.id(), Email: n.Email, Nickname: n.Nickname, Role: n.Role, Status: account.StatusActive, InviteID: n.InviteID, CreatedAt: n.CreatedAt}
	s.Accounts[a.ID] = &a
	return a, nil
}

func (s *Store) SetNickname(_ context.Context, accountID, nickname string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	if holder := s.holder(nickname); holder != "" && holder != accountID {
		return account.ErrNicknameTaken
	}
	if a, ok := s.Accounts[accountID]; ok {
		a.Nickname = nickname
	}
	return nil
}

func (s *Store) RoomNameHolder(_ context.Context, roomName string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.holder(roomName), s.Err
}

// holder is the account whose nickname gives the same room name. The caller holds s.mu.
func (s *Store) holder(nickname string) string {
	label := roomname.Label(nickname)
	for id, a := range s.Accounts {
		if label != "" && roomname.Label(a.Nickname) == label {
			return id
		}
	}
	return ""
}

func (s *Store) InsertRequest(_ context.Context, r account.Request) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	s.Requests[r.ID] = &r
	return nil
}

func (s *Store) FindRequest(_ context.Context, id string) (*account.Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	if r, ok := s.Requests[id]; ok {
		c := *r
		return &c, nil
	}
	return nil, nil
}

func (s *Store) FindRequestByLink(_ context.Context, linkHash string) (*account.Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	for _, r := range s.Requests {
		if r.LinkHash == linkHash {
			c := *r
			return &c, nil
		}
	}
	return nil, nil
}

func (s *Store) SetRequestState(_ context.Context, id, from, to, accountID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return false, s.Err
	}
	r, ok := s.Requests[id]
	if !ok || r.State != from {
		return false, nil
	}
	r.State = to
	if accountID != "" {
		r.AccountID = accountID
	}
	return true, nil
}

func (s *Store) TakeCodeAttempt(_ context.Context, id string, max int, now time.Time) (*account.Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	r, ok := s.Requests[id]
	if !ok || r.State != account.RequestPending || !now.Before(r.ExpiresAt) || r.Attempts >= max {
		return nil, nil
	}
	r.Attempts++
	c := *r
	return &c, nil
}

func (s *Store) InsertSession(_ context.Context, sess account.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	s.Sessions[sess.TokenHash] = &sess
	return nil
}

func (s *Store) FindSession(_ context.Context, hash string) (*account.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	sess, ok := s.Sessions[hash]
	if !ok || s.Revoked[hash] {
		return nil, nil
	}
	c := *sess
	return &c, nil
}

func (s *Store) RevokeSession(_ context.Context, hash string, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	s.Revoked[hash] = true
	return nil
}

func (s *Store) InsertLoginQR(_ context.Context, q account.LoginQR) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	s.LoginQRs[q.CodeHash] = &q
	return nil
}

func (s *Store) TakeLoginQR(_ context.Context, hash string, now time.Time) (*account.LoginQR, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	q, ok := s.LoginQRs[hash]
	if !ok || !now.Before(q.ExpiresAt) {
		return nil, nil
	}
	delete(s.LoginQRs, hash)
	return q, nil
}
