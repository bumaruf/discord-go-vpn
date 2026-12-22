// Package links is the meeting point of a share link: a browser without an account leaves its
// WebRTC offer, the app that made the link takes it and answers, and the two connect directly.
// It lives in memory, for the seconds that takes.
package links

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"sync"
	"time"
)

const (
	// TTL is how long a link works, as long as its app stays open.
	TTL = 24 * time.Hour
	// PollWait is how long Next waits for a visit.
	PollWait = 10 * time.Second
	// AnswerWait is how long a browser waits for the app's answer. Both waits fit in the server's
	// 15s read and write timeouts.
	AnswerWait = 10 * time.Second
	// offlineAfter without a Next, the app that made the link is taken for closed.
	offlineAfter = 30 * time.Second

	// MaxPerAccount links at once, for an account open on more than one PC.
	MaxPerAccount = 3
	// Visits waiting for an answer. A visitor reloading the page gets a second one; a link takes a
	// few, so one address can't fill it; the total bounds the memory the offers hold.
	maxPerVisitor = 2
	maxPerLink    = 8
	maxWaiting    = 256
)

var (
	ErrNotFound = errors.New("no such link")
	ErrOffline  = errors.New("the app that made the link is not answering")
	ErrBusy     = errors.New("too many visits waiting")
	// ErrTooManyLinks: every link the account may have is in use.
	ErrTooManyLinks = errors.New("too many links open")
	ErrNoVisit      = errors.New("the visit is over or was answered")
)

// Offer and Answer are opaque here: the two sides sign them with the link's secret.
type Offer struct{ SDP, MAC string }

// Answer has Refused, which says why, instead of the other two when the app turns the visit down.
type Answer struct{ SDP, MAC, Refused string }

type Link struct {
	ID        string
	ExpiresAt time.Time
}

// Visit is a browser's offer on its way to the app.
type Visit struct {
	ID string
	Offer
}

type link struct {
	Link
	accountID string
	// polled is when the app last asked for a visit.
	polled time.Time
	visits map[string]*visit
	queue  []*visit
	// arrived wakes a Next; gone is closed when the link ends.
	arrived chan struct{}
	gone    chan struct{}
}

type visit struct {
	Visit
	visitor string
	answer  chan Answer
}

type Service struct {
	now    func() time.Time
	random io.Reader
	// pollWait and answerWait are the constants; tests shorten them.
	pollWait, answerWait time.Duration

	mu      sync.Mutex
	byID    map[string]*link
	waiting int
	closed  chan struct{}
	close   sync.Once
}

func New(now func() time.Time) *Service {
	return &Service{
		now: now, random: rand.Reader, pollWait: PollWait, answerWait: AnswerWait,
		byID: map[string]*link{}, closed: make(chan struct{}),
	}
}

// Create opens a link for the account. At the limit it takes the place of one whose app is closed.
func (s *Service) Create(accountID string) (Link, error) {
	id, err := s.token()
	if err != nil {
		return Link{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.sweep(now)
	var stale *link
	count := 0
	for _, l := range s.byID {
		if l.accountID != accountID {
			continue
		}
		count++
		if l.offline(now) && (stale == nil || l.polled.Before(stale.polled)) {
			stale = l
		}
	}
	if count >= MaxPerAccount {
		if stale == nil {
			return Link{}, ErrTooManyLinks
		}
		s.remove(stale)
	}
	l := &link{
		Link: Link{ID: id, ExpiresAt: now.Add(TTL)}, accountID: accountID, polled: now,
		visits: map[string]*visit{}, arrived: make(chan struct{}, 1), gone: make(chan struct{}),
	}
	s.byID[id] = l
	return l.Link, nil
}

// Delete ends a link of the account; its waiting visits hear that it is gone.
func (s *Service) Delete(accountID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.owned(accountID, id)
	if err != nil {
		return err
	}
	s.remove(l)
	return nil
}

// Known reports whether the link exists, before anything of a visit is read.
func (s *Service) Known(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep(s.now())
	_, ok := s.byID[id]
	return ok
}

// Next waits for a visit to the account's link; false when nobody came for a while.
func (s *Service) Next(ctx context.Context, accountID, id string) (Visit, bool, error) {
	timeout := time.NewTimer(s.pollWait)
	defer timeout.Stop()
	for {
		s.mu.Lock()
		l, err := s.owned(accountID, id)
		if err != nil {
			s.mu.Unlock()
			return Visit{}, false, err
		}
		l.polled = s.now()
		if len(l.queue) > 0 {
			v := l.queue[0]
			l.queue = l.queue[1:]
			s.mu.Unlock()
			return v.Visit, true, nil
		}
		s.mu.Unlock()
		select {
		case <-l.arrived:
		case <-l.gone:
			return Visit{}, false, ErrNotFound
		case <-timeout.C:
			return Visit{}, false, nil
		case <-s.closed:
			return Visit{}, false, nil
		case <-ctx.Done():
			return Visit{}, false, ctx.Err()
		}
	}
}

// Answer gives the browser of a visit the app's answer.
func (s *Service) Answer(accountID, id, visitID string, answer Answer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.owned(accountID, id)
	if err != nil {
		return err
	}
	v, ok := l.visits[visitID]
	if !ok {
		return ErrNoVisit
	}
	s.forget(l, v)
	v.answer <- answer
	return nil
}

// Offer leaves a browser's offer on the link and waits for the answer. visitor tells one address
// from another.
func (s *Service) Offer(ctx context.Context, visitor, id string, offer Offer) (Answer, error) {
	visitID, err := s.token()
	if err != nil {
		return Answer{}, err
	}
	v := &visit{Visit: Visit{ID: visitID, Offer: offer}, visitor: visitor, answer: make(chan Answer, 1)}
	l, err := s.enter(id, v)
	if err != nil {
		return Answer{}, err
	}
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.forget(l, v)
	}()
	timeout := time.NewTimer(s.answerWait)
	defer timeout.Stop()
	select {
	case a := <-v.answer:
		return a, nil
	case <-l.gone:
		return Answer{}, ErrNotFound
	case <-timeout.C:
		return Answer{}, ErrOffline
	case <-s.closed:
		return Answer{}, ErrOffline
	case <-ctx.Done():
		return Answer{}, ctx.Err()
	}
}

func (s *Service) enter(id string, v *visit) (*link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.sweep(now)
	l, ok := s.byID[id]
	if !ok {
		return nil, ErrNotFound
	}
	if l.offline(now) {
		return nil, ErrOffline
	}
	same := 0
	for _, other := range l.visits {
		if other.visitor == v.visitor {
			same++
		}
	}
	if same >= maxPerVisitor || len(l.visits) >= maxPerLink || s.waiting >= maxWaiting {
		return nil, ErrBusy
	}
	l.visits[v.ID] = v
	l.queue = append(l.queue, v)
	s.waiting++
	select {
	case l.arrived <- struct{}{}:
	default:
	}
	return l, nil
}

// Close ends every wait, so the server can shut down.
func (s *Service) Close() { s.close.Do(func() { close(s.closed) }) }

func (l *link) offline(now time.Time) bool { return now.Sub(l.polled) >= offlineAfter }

// owned finds a link of the account; another account's is as good as none. Callers hold mu.
func (s *Service) owned(accountID, id string) (*link, error) {
	s.sweep(s.now())
	l, ok := s.byID[id]
	if !ok || l.accountID != accountID {
		return nil, ErrNotFound
	}
	return l, nil
}

// forget drops a visit that was answered or gave up. Callers hold mu.
func (s *Service) forget(l *link, v *visit) {
	if _, ok := l.visits[v.ID]; !ok {
		return
	}
	delete(l.visits, v.ID)
	s.waiting--
	for i, queued := range l.queue {
		if queued == v {
			l.queue = append(l.queue[:i:i], l.queue[i+1:]...)
			break
		}
	}
}

func (s *Service) sweep(now time.Time) {
	for _, l := range s.byID {
		if !now.Before(l.ExpiresAt) {
			s.remove(l)
		}
	}
}

func (s *Service) remove(l *link) {
	for _, v := range l.visits {
		s.forget(l, v)
	}
	delete(s.byID, l.ID)
	close(l.gone)
}

func (s *Service) token() (string, error) {
	b := make([]byte, 16)
	if _, err := io.ReadFull(s.random, b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
