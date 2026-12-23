// Package account holds the accounts of v2: passwordless login by an emailed code or a login QR,
// signup with an access key, and the sessions the app and the panel keep afterwards.
package account

import (
	"context"
	crand "crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/accesskey"
	vpnmail "github.com/bumaruf/discord-go-vpn/internal/provisiond/mail"
	"github.com/bumaruf/discord-go-vpn/internal/roomname"
)

// Stored values.
const (
	RoleUser  = "user"
	RoleAdmin = "admin"

	StatusActive    = "active"
	StatusSuspended = "suspended"

	RequestPending  = "pending"
	RequestApproved = "approved"
	// RequestConsumed is a request whose session the app already took.
	RequestConsumed = "consumed"
)

const (
	// RequestTTL is how long a login's code, or its link and poll, stay valid.
	RequestTTL = 10 * time.Minute
	// CodeAttempts is how many codes one request takes, right or wrong.
	CodeAttempts = 5
	// sessionCacheTTL spares the database a lookup on every app request, at the cost of a
	// revoked session working up to this long unless Invalidate drops it.
	sessionCacheTTL = 60 * time.Second

	SessionPrefix = "gvs_"
	secretBytes   = 32
	maxEmail      = 254
)

var (
	ErrInvalidEmail    = errors.New("invalid email")
	ErrInvalidNickname = errors.New("invalid nickname")
	// ErrNicknameTaken refuses a nickname whose room name (internal/roomname) is another account's.
	ErrNicknameTaken = errors.New("nickname taken")
	// ErrNoAccount answers a login for an email without account and without access key.
	ErrNoAccount = errors.New("no account for this email")
	ErrSuspended = errors.New("account suspended")
	// ErrInvalidInvite covers an invite that doesn't exist, is revoked, expired or full.
	ErrInvalidInvite = errors.New("invalid invite")
	// ErrRequestGone covers an unknown, expired or already used login request.
	ErrRequestGone = errors.New("login request gone")
	ErrEmailTaken  = errors.New("email already has an account")
)

// WrongCodeError refuses a typed code; at Left 0 the request takes no other.
type WrongCodeError struct {
	Email string
	Left  int
}

func (e *WrongCodeError) Error() string { return "wrong login code" }

type Account struct {
	ID        string
	Email     string
	Nickname  string // empty until the person chooses one, never made from the email
	Role      string
	Status    string
	InviteID  string // empty for an account created without invite (the first admins)
	CreatedAt time.Time
}

type NewAccount struct {
	Email     string
	Nickname  string
	Role      string
	InviteID  string // a signup redeems one use of it; empty creates without invite
	CreatedAt time.Time
}

// Request is a login under way. CodeHash is set when the person types the code, which only the
// email has; Code when they press the email's button instead (LoginInput.TypedCode).
type Request struct {
	ID         string
	Email      string
	Code       string
	DeviceName string
	PollHash   string
	LinkHash   string
	CodeHash   string
	// Attempts counts the codes typed so far.
	Attempts int
	// Signup is set when the request creates the account on approval.
	Signup    *Signup
	State     string
	AccountID string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type Signup struct {
	InviteID string // empty for an email listed in ADMIN_EMAILS
	Nickname string
}

type Session struct {
	TokenHash  string
	AccountID  string
	DeviceName string
	CreatedAt  time.Time
}

// SignupInvite is the part of an invite a signup checks.
type SignupInvite struct {
	ID    string
	Label string
}

// Store is what accounts read and write in the database.
type Store interface {
	// FindAccountByEmail and FindAccount return nil, nil when nothing matches.
	FindAccountByEmail(ctx context.Context, email string) (*Account, error)
	FindAccount(ctx context.Context, id string) (*Account, error)
	// FindSignupInvite returns the active, unexpired invite with this access key that has signups
	// left, or nil. FindSignupInviteByID finds one by its id, a v1 invite included.
	FindSignupInvite(ctx context.Context, key string, now time.Time) (*SignupInvite, error)
	FindSignupInviteByID(ctx context.Context, id string, now time.Time) (*SignupInvite, error)
	// CreateAccount redeems one signup of the invite and inserts the account. It returns
	// ErrInvalidInvite when the invite has no signup left and ErrEmailTaken when the email
	// already has an account, giving the signup back.
	CreateAccount(ctx context.Context, a NewAccount) (Account, error)
	// SetNickname and CreateAccount return ErrNicknameTaken when the nickname's room name is
	// another account's.
	SetNickname(ctx context.Context, accountID, nickname string) error
	// RoomNameHolder returns the id of the account with this room name, or empty.
	RoomNameHolder(ctx context.Context, roomName string) (string, error)

	InsertRequest(ctx context.Context, r Request) error
	// FindRequest and FindRequestByLink return nil, nil when nothing matches.
	FindRequest(ctx context.Context, id string) (*Request, error)
	FindRequestByLink(ctx context.Context, linkHash string) (*Request, error)
	// SetRequestState moves the request from one state to another, setting accountID when not
	// empty, and returns false when it wasn't in from.
	SetRequestState(ctx context.Context, id, from, to, accountID string) (bool, error)
	// TakeCodeAttempt counts one more code for a pending, unexpired request and returns it with
	// the count, or nil when it is over or already took max.
	TakeCodeAttempt(ctx context.Context, id string, max int, now time.Time) (*Request, error)

	InsertSession(ctx context.Context, s Session) error
	// FindSession returns nil, nil for an unknown or revoked session.
	FindSession(ctx context.Context, tokenHash string) (*Session, error)
	RevokeSession(ctx context.Context, tokenHash string, at time.Time) error

	InsertLoginQR(ctx context.Context, q LoginQR) error
	// TakeLoginQR deletes and returns the login QR with this hash unless it expired by now, or
	// returns nil, nil: of two calls at once, only one gets it.
	TakeLoginQR(ctx context.Context, codeHash string, now time.Time) (*LoginQR, error)
}

type Options struct {
	Store  Store
	Mail   vpnmail.Sender
	Now    func() time.Time
	Random io.Reader
	// AppURL is where the public pages live; the email's button opens AppURL/auth/<token>.
	AppURL string
	// AdminEmails may sign up without access key and always hold the admin role.
	AdminEmails []string
}

type Service struct {
	store  Store
	mail   vpnmail.Sender
	now    func() time.Time
	random io.Reader
	appURL string
	admins []string
	// passSecret signs the invite passes, which don't outlive the process.
	passSecret []byte

	mu      sync.Mutex
	cache   map[string]cachedSession
	sweptAt time.Time
	// invalidations counts InvalidateAccount's calls: a lookup one of them overtook isn't cached.
	invalidations int
}

type cachedSession struct {
	identity  Identity
	valid     bool
	expiresAt time.Time
}

func New(o Options) *Service {
	passSecret := make([]byte, secretBytes)
	_, _ = crand.Read(passSecret) // never fails
	return &Service{
		store:  o.Store,
		mail:   o.Mail,
		now:    o.Now,
		random: o.Random,
		appURL: strings.TrimRight(o.AppURL, "/"),
		admins: normalizeEmails(o.AdminEmails),
		cache:  make(map[string]cachedSession),

		passSecret: passSecret,
	}
}

func normalizeEmails(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, e := range raw {
		if e, err := NormalizeEmail(e); err == nil {
			out = append(out, e)
		}
	}
	return out
}

// NormalizeEmail lowercases and trims the address, rejecting anything but a bare address.
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > maxEmail {
		return "", ErrInvalidEmail
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
		return "", ErrInvalidEmail
	}
	return email, nil
}

type LoginInput struct {
	Email      string
	DeviceName string
	// AccessKey, a key or an invite pass, and Nickname are only read when the email has no
	// account yet.
	AccessKey string
	Nickname  string
	// TypedCode says the client asks the person for the emailed code. The others, from v1, show
	// a code of their own and wait for the email's button.
	TypedCode bool
}

type Started struct {
	RequestID  string
	PollSecret string
	// Code is what a client waiting for the button shows. It is empty for a typed code: whoever
	// asks for a login must not learn it.
	Code      string
	ExpiresAt time.Time
}

// StartLogin creates a login request and emails its code or link. Without an account, the
// request signs up with the access key, or without one for an email listed as admin.
func (s *Service) StartLogin(ctx context.Context, in LoginInput) (Started, error) {
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return Started{}, err
	}

	existing, err := s.store.FindAccountByEmail(ctx, email)
	if err != nil {
		return Started{}, err
	}

	var signup *Signup
	switch {
	case existing != nil && existing.Status == StatusSuspended:
		return Started{}, ErrSuspended
	case existing == nil:
		signup, err = s.signupFor(ctx, email, in)
		if err != nil {
			return Started{}, err
		}
	}

	id, err := s.secret(16)
	if err != nil {
		return Started{}, err
	}
	poll, err := s.secret(secretBytes)
	if err != nil {
		return Started{}, err
	}
	link, err := s.secret(secretBytes)
	if err != nil {
		return Started{}, err
	}
	now := s.now()
	r := Request{
		ID:         id,
		Email:      email,
		DeviceName: in.DeviceName,
		PollHash:   Hash(poll),
		// Its index is unique, so a request for a typed code has one too, of a link nobody gets.
		LinkHash:  Hash(link),
		Signup:    signup,
		State:     RequestPending,
		CreatedAt: now,
		ExpiresAt: now.Add(RequestTTL),
	}
	mail := loginMail{AppURL: s.appURL, To: email, Device: in.DeviceName, Signup: signup != nil}
	if in.TypedCode {
		if mail.Code, err = s.code(typedCodeDigits); err != nil {
			return Started{}, err
		}
		r.CodeHash = codeHash(poll, mail.Code)
	} else {
		if r.Code, err = s.code(shownCodeDigits); err != nil {
			return Started{}, err
		}
		mail.Code, mail.Link = r.Code, s.appURL+"/auth/"+link
	}
	msg, err := loginMessage(mail)
	if err != nil {
		return Started{}, err
	}
	if err := s.store.InsertRequest(ctx, r); err != nil {
		return Started{}, err
	}
	if err := s.mail.Send(ctx, msg); err != nil {
		return Started{}, fmt.Errorf("sending the login email: %w", err)
	}
	return Started{RequestID: id, PollSecret: poll, Code: r.Code, ExpiresAt: r.ExpiresAt}, nil
}

func (s *Service) signupFor(ctx context.Context, email string, in LoginInput) (*Signup, error) {
	nickname := strings.TrimSpace(in.Nickname)
	if nickname != "" {
		var ok bool
		if nickname, ok = CleanNickname(nickname); !ok {
			return nil, ErrInvalidNickname
		}
	}
	if s.isAdmin(email) {
		return &Signup{Nickname: nickname}, nil
	}
	if in.AccessKey == "" {
		return nil, ErrNoAccount
	}
	invite, err := s.findInvite(ctx, email, in.AccessKey)
	if err != nil {
		return nil, err
	}
	if invite == nil {
		return nil, ErrInvalidInvite
	}
	return &Signup{InviteID: invite.ID, Nickname: nickname}, nil
}

// findInvite returns the invite behind an access key or an invite pass while it takes signups,
// or nil.
func (s *Service) findInvite(ctx context.Context, email, typed string) (*SignupInvite, error) {
	if key, ok := accesskey.Parse(typed); ok {
		return s.store.FindSignupInvite(ctx, key, s.now())
	}
	if id, ok := s.passInvite(typed, email); ok {
		return s.store.FindSignupInviteByID(ctx, id, s.now())
	}
	return nil, nil
}

// EnterCode ends a login with the code the person typed: the account of a signup is created,
// and the session is handed out, only once.
func (s *Service) EnterCode(ctx context.Context, requestID, pollSecret, code string) (PollResult, error) {
	r, err := s.requestFor(ctx, requestID, pollSecret)
	if err != nil {
		return PollResult{}, err
	}
	// A request for the button has a code its asker sees, which must never sign in.
	if r.CodeHash == "" {
		return PollResult{}, ErrRequestGone
	}
	// Counted before comparing, so codes sent at once can't pass the limit.
	if r, err = s.store.TakeCodeAttempt(ctx, requestID, CodeAttempts, s.now()); err != nil {
		return PollResult{}, err
	}
	if r == nil {
		return PollResult{}, ErrRequestGone
	}
	if subtle.ConstantTimeCompare([]byte(r.CodeHash), []byte(codeHash(pollSecret, code))) != 1 {
		return PollResult{}, &WrongCodeError{Email: r.Email, Left: CodeAttempts - r.Attempts}
	}

	accountID, err := s.requestAccount(ctx, r)
	if err != nil {
		return PollResult{}, err
	}
	return s.consume(ctx, r, accountID, RequestPending)
}

// codeHash is how a typed code is stored. The poll secret, which only the client has, keeps
// someone who reads the database from trying the million codes against it.
func codeHash(pollSecret, code string) string { return Hash(pollSecret + ":" + code) }

// requestAccount is the account a request logs into, created now for a signup.
func (s *Service) requestAccount(ctx context.Context, r *Request) (string, error) {
	if r.Signup != nil {
		// Signed up meanwhile, by another request or by this one before it failed: the key, which
		// that may have used up, isn't needed again.
		existing, err := s.store.FindAccountByEmail(ctx, r.Email)
		if err != nil {
			return "", err
		}
		if existing == nil {
			return s.createAccount(ctx, r)
		}
	}
	return s.activeAccountID(ctx, r.Email)
}

// LinkInfo is what the page behind the email's button shows before the person confirms.
type LinkInfo struct {
	Email      string
	DeviceName string
	Code       string
	Signup     bool
	ExpiresAt  time.Time
}

// Link describes the pending request behind a link token. Opening the link changes nothing,
// so a mail scanner that follows it can't log anyone in.
func (s *Service) Link(ctx context.Context, linkToken string) (LinkInfo, error) {
	r, err := s.pendingByLink(ctx, linkToken)
	if err != nil {
		return LinkInfo{}, err
	}
	return LinkInfo{Email: r.Email, DeviceName: r.DeviceName, Code: r.Code, Signup: r.Signup != nil, ExpiresAt: r.ExpiresAt}, nil
}

// Confirm approves the request behind a link token, creating the account of a signup.
func (s *Service) Confirm(ctx context.Context, linkToken string) error {
	r, err := s.pendingByLink(ctx, linkToken)
	if err != nil {
		return err
	}

	accountID, err := s.requestAccount(ctx, r)
	if err != nil {
		return err
	}
	ok, err := s.store.SetRequestState(ctx, r.ID, RequestPending, RequestApproved, accountID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrRequestGone
	}
	return nil
}

func (s *Service) createAccount(ctx context.Context, r *Request) (string, error) {
	role := RoleUser
	if s.isAdmin(r.Email) {
		role = RoleAdmin
	}
	signup := NewAccount{
		Email:     r.Email,
		Nickname:  r.Signup.Nickname,
		Role:      role,
		InviteID:  r.Signup.InviteID,
		CreatedAt: s.now(),
	}
	a, err := s.store.CreateAccount(ctx, signup)
	if errors.Is(err, ErrNicknameTaken) {
		// The app asks an account without one to choose.
		signup.Nickname = ""
		a, err = s.store.CreateAccount(ctx, signup)
	}
	if errors.Is(err, ErrEmailTaken) {
		// Two signups for the same email: the second just logs into the first.
		return s.activeAccountID(ctx, r.Email)
	}
	if err != nil {
		return "", err
	}
	return a.ID, nil
}

func (s *Service) activeAccountID(ctx context.Context, email string) (string, error) {
	a, err := s.store.FindAccountByEmail(ctx, email)
	if err != nil {
		return "", err
	}
	if a == nil {
		return "", ErrRequestGone
	}
	if a.Status == StatusSuspended {
		return "", ErrSuspended
	}
	return a.ID, nil
}

func (s *Service) pendingByLink(ctx context.Context, linkToken string) (*Request, error) {
	if linkToken == "" {
		return nil, ErrRequestGone
	}
	r, err := s.store.FindRequestByLink(ctx, Hash(linkToken))
	if err != nil {
		return nil, err
	}
	if r == nil || r.State != RequestPending || !s.now().Before(r.ExpiresAt) {
		return nil, ErrRequestGone
	}
	return r, nil
}

// PollResult is the app's answer while it waits: Token is empty until the link is confirmed.
type PollResult struct {
	Token   string
	Account Account
}

// Poll returns the session once the request is approved, only once.
func (s *Service) Poll(ctx context.Context, requestID, pollSecret string) (PollResult, error) {
	r, err := s.requestFor(ctx, requestID, pollSecret)
	if err != nil {
		return PollResult{}, err
	}
	switch {
	case r.State == RequestPending && s.now().Before(r.ExpiresAt):
		return PollResult{}, nil
	case r.State != RequestApproved:
		return PollResult{}, ErrRequestGone
	}

	return s.consume(ctx, r, r.AccountID, RequestApproved)
}

// requestFor returns the request to the client that asked for it, the only one with its secret.
func (s *Service) requestFor(ctx context.Context, requestID, pollSecret string) (*Request, error) {
	r, err := s.store.FindRequest(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if r == nil || subtle.ConstantTimeCompare([]byte(r.PollHash), []byte(Hash(pollSecret))) != 1 {
		return nil, ErrRequestGone
	}
	return r, nil
}

// consume spends the request, which is in state from, on a session of the account.
func (s *Service) consume(ctx context.Context, r *Request, accountID, from string) (PollResult, error) {
	// Checked before consuming the request, so every later poll still says why.
	a, err := s.store.FindAccount(ctx, accountID)
	if err != nil {
		return PollResult{}, err
	}
	if a == nil {
		return PollResult{}, ErrRequestGone
	}
	if a.Status == StatusSuspended {
		return PollResult{}, ErrSuspended
	}

	ok, err := s.store.SetRequestState(ctx, r.ID, from, RequestConsumed, accountID)
	if err != nil {
		return PollResult{}, err
	}
	if !ok {
		return PollResult{}, ErrRequestGone
	}
	return s.newSession(ctx, *a, r.DeviceName)
}

func (s *Service) newSession(ctx context.Context, a Account, deviceName string) (PollResult, error) {
	secret, err := s.secret(secretBytes)
	if err != nil {
		return PollResult{}, err
	}
	token := SessionPrefix + secret
	if err := s.store.InsertSession(ctx, Session{TokenHash: Hash(token), AccountID: a.ID, DeviceName: deviceName, CreatedAt: s.now()}); err != nil {
		return PollResult{}, err
	}
	a.Role = s.effectiveRole(a)
	return PollResult{Token: token, Account: a}, nil
}

// Identity is who a session token belongs to.
type Identity struct {
	Account    Account
	DeviceName string
}

// Authenticate resolves a session token. ok is false for anything but a live session of an
// active account, with ErrSuspended for a suspended one; any other err means the database
// couldn't answer, which isn't cached.
func (s *Service) Authenticate(ctx context.Context, token string) (id Identity, ok bool, err error) {
	if !strings.HasPrefix(token, SessionPrefix) || len(token) > 128 {
		return Identity{}, false, nil
	}
	hash := Hash(token)
	c, invalidations, found := s.cached(hash)
	if !found {
		id, ok, err := s.lookup(ctx, hash)
		if err != nil {
			return Identity{}, false, err
		}
		c = cachedSession{identity: id, valid: ok, expiresAt: s.now().Add(sessionCacheTTL)}
		s.remember(hash, c, invalidations)
	}
	switch {
	case c.valid:
		return c.identity, true, nil
	case c.identity.Account.Status == StatusSuspended:
		return Identity{}, false, ErrSuspended
	}
	return Identity{}, false, nil
}

func (s *Service) lookup(ctx context.Context, hash string) (Identity, bool, error) {
	sess, err := s.store.FindSession(ctx, hash)
	if err != nil || sess == nil {
		return Identity{}, false, err
	}
	a, err := s.store.FindAccount(ctx, sess.AccountID)
	if err != nil || a == nil {
		return Identity{}, false, err
	}
	if a.Status != StatusActive {
		// The account stays in the cached answer so InvalidateAccount finds it on reactivation.
		return Identity{Account: *a}, false, nil
	}
	a.Role = s.effectiveRole(*a)
	return Identity{Account: *a, DeviceName: sess.DeviceName}, true, nil
}

// Logout revokes the session behind token.
func (s *Service) Logout(ctx context.Context, token string) error {
	hash := Hash(token)
	s.mu.Lock()
	delete(s.cache, hash)
	s.mu.Unlock()
	return s.store.RevokeSession(ctx, hash, s.now())
}

// CheckNickname returns ErrNicknameTaken when the nickname's room name is another account's.
func (s *Service) CheckNickname(ctx context.Context, accountID, nickname string) error {
	holder, err := s.store.RoomNameHolder(ctx, roomname.Label(nickname))
	if err != nil {
		return err
	}
	if holder != "" && holder != accountID {
		return ErrNicknameTaken
	}
	return nil
}

// SetNickname gives the account a new nickname, under CleanNickname's rules, and returns the
// account with it.
func (s *Service) SetNickname(ctx context.Context, a Account, nickname string) (Account, error) {
	nickname, ok := CleanNickname(nickname)
	if !ok {
		return Account{}, ErrInvalidNickname
	}
	if err := s.store.SetNickname(ctx, a.ID, nickname); err != nil {
		return Account{}, err
	}
	s.InvalidateAccount(a.ID)
	a.Nickname = nickname
	return a, nil
}

// InvalidateAccount drops the cached sessions of an account, so a change to it takes effect now.
func (s *Service) InvalidateAccount(accountID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invalidations++
	for hash, c := range s.cache {
		if c.identity.Account.ID == accountID {
			delete(s.cache, hash)
		}
	}
}

func (s *Service) cached(hash string) (c cachedSession, invalidations int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok = s.cache[hash]
	if !ok || !s.now().Before(c.expiresAt) {
		return cachedSession{}, s.invalidations, false
	}
	return c, s.invalidations, true
}

func (s *Service) remember(hash string, c cachedSession, invalidations int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.invalidations != invalidations {
		return
	}
	// Swept at most once per TTL, so made-up tokens can't grow the cache past one TTL of requests.
	now := s.now()
	if now.Sub(s.sweptAt) >= sessionCacheTTL {
		for h, old := range s.cache {
			if !now.Before(old.expiresAt) {
				delete(s.cache, h)
			}
		}
		s.sweptAt = now
	}
	s.cache[hash] = c
}

// AdminByEnvironment reports whether ADMIN_EMAILS lists the account, which keeps it an admin
// whatever role is stored.
func (s *Service) AdminByEnvironment(ctx context.Context, accountID string) (bool, error) {
	a, err := s.store.FindAccount(ctx, accountID)
	if err != nil || a == nil {
		return false, err
	}
	return s.isAdmin(a.Email), nil
}

// EffectiveRole is the account's role, counting ADMIN_EMAILS.
func (s *Service) EffectiveRole(a Account) string {
	return s.effectiveRole(a)
}

func (s *Service) effectiveRole(a Account) string {
	if s.isAdmin(a.Email) {
		return RoleAdmin
	}
	return a.Role
}

func (s *Service) isAdmin(email string) bool {
	return slices.Contains(s.admins, email)
}

func (s *Service) secret(n int) (string, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(s.random, b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

const (
	typedCodeDigits = 6
	// shownCodeDigits is the code a v1 client and the email both show, so the person can tell
	// their own request from one someone else started with their address.
	shownCodeDigits = 4
)

func (s *Service) code(digits int) (string, error) {
	limit := big.NewInt(10)
	n, err := crand.Int(s.random, limit.Exp(limit, big.NewInt(int64(digits)), nil))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", digits, n), nil
}

// Hash is how secrets are stored: SHA-256, hex.
func Hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// CleanNickname trims the nickname and accepts 2 to 24 printable characters that make a room name.
func CleanNickname(raw string) (string, bool) {
	n := strings.TrimSpace(raw)
	count := 0
	for _, r := range n {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
		count++
	}
	if count < 2 || count > 24 || roomname.Label(n) == "" {
		return "", false
	}
	return n, true
}
