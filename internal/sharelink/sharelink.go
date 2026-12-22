// Package sharelink sends one file from this PC to a browser that opens a link, straight from one
// to the other over WebRTC. provisiond only carries the two session descriptions; the bytes and the
// file's name never reach it. A link serves one download at a time, for as long as Run runs.
package sharelink

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
)

var (
	ErrExpired = errors.New("o link venceu; gere outro")
	ErrGone    = errors.New("o servidor não tem mais este link; gere outro")

	errWrongSecret = errors.New("the offer was not signed with the link's secret")
	errBusy        = errors.New("a download is under way")
)

const (
	firstRetry = time.Second
	lastRetry  = 10 * time.Second
	// deleteTimeout bounds the goodbye to the server, after Run's context ended.
	deleteTimeout = 3 * time.Second
)

// API is the server's side of a link; *apiclient.Client is one.
type API interface {
	CreateShareLink(ctx context.Context) (apiclient.ShareLink, error)
	DeleteShareLink(ctx context.Context, id string) error
	// NextShareVisit waits for someone to open the link; false when nobody did for a while.
	NextShareVisit(ctx context.Context, id string) (apiclient.ShareVisit, bool, error)
	AnswerShareVisit(ctx context.Context, id, visit string, answer apiclient.ShareAnswer) error
}

// Events tell what happens to the link; every function is optional.
type Events struct {
	Ready func(url string, expiresAt time.Time)
	// Opened: a browser is connected and sees the file's name and size.
	Opened func()
	// Started: it asked for the file.
	Started  func()
	Progress func(sent int64)
	// Ended: the visit is over, and the link waits for the next one.
	Ended func(Result)
}

// Link is one file offered by one link.
type Link struct {
	API  API
	File File
	// Site is where the page lives, such as https://shade.bumaruf.dev.
	Site   string
	Events Events

	// Tests set these; zero means the real network and waits.
	engine *webrtc.SettingEngine
	stun   []string
	limits limits
}

// Run opens the link and serves it until ctx ends, which also stops a download under way, or the
// link is over: ErrExpired, ErrGone or what the server refused it with.
func (l *Link) Run(ctx context.Context) error {
	secret, err := newSecret()
	if err != nil {
		return err
	}
	created, err := l.API.CreateShareLink(ctx)
	if err != nil {
		return err
	}
	defer func() {
		bye, cancel := context.WithTimeout(context.WithoutCancel(ctx), deleteTimeout)
		defer cancel()
		_ = l.API.DeleteShareLink(bye, created.ID)
	}()
	expiresAt, err := time.Parse(time.RFC3339, created.ExpiresAt)
	if err != nil {
		return err
	}
	if l.Events.Ready != nil {
		l.Events.Ready(l.Site+"/share#"+created.ID+"."+secret.String(), expiresAt)
	}

	d := &desk{link: l, id: created.ID, secret: secret}
	err = d.serve(ctx, expiresAt)
	// ctx ends the visits by itself; without it, what is being downloaded finishes even if nobody
	// else can open the link.
	d.endUnlessDownloading()
	d.visits.Wait()
	return err
}

// desk takes the visits of a link in: one at a time, and a new one takes the place of one that
// hasn't started its download, which may be a page reloaded or left behind.
type desk struct {
	link   *Link
	id     string
	secret Secret

	visits sync.WaitGroup

	mu      sync.Mutex
	current *seat
}

type seat struct {
	cancel      context.CancelCauseFunc
	downloading bool
	left        chan struct{}
}

func (d *desk) serve(ctx context.Context, expiresAt time.Time) error {
	wait := firstRetry
	for {
		if !time.Now().Before(expiresAt) {
			return ErrExpired
		}
		offer, ok, err := d.link.API.NextShareVisit(ctx, d.id)
		switch {
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case apiclient.IsNotFound(err):
			if !time.Now().Before(expiresAt) {
				return ErrExpired
			}
			return ErrGone
		case apiclient.IsSignedOut(err):
			return err
		case err != nil:
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return context.Cause(ctx)
			}
			wait = min(wait*2, lastRetry)
			continue
		}
		wait = firstRetry
		if ok {
			d.receive(ctx, offer)
		}
	}
}

// receive starts a visit, or refuses it so the browser knows at once.
func (d *desk) receive(ctx context.Context, offer apiclient.ShareVisit) {
	if !d.secret.signedOffer(offer.SDP, offer.MAC) {
		d.refuse(ctx, offer, errWrongSecret)
		return
	}
	d.mu.Lock()
	before := d.current
	if before != nil && before.downloading {
		d.mu.Unlock()
		d.refuse(ctx, offer, errBusy)
		return
	}
	visitCtx, cancel := context.WithCancelCause(ctx)
	s := &seat{cancel: cancel, left: make(chan struct{})}
	d.current = s
	d.mu.Unlock()
	if before != nil {
		before.cancel(errReplaced)
	}
	d.visits.Go(func() {
		defer cancel(nil)
		defer d.leave(s)
		if before != nil {
			<-before.left
		}
		d.host(visitCtx, s, offer)
	})
}

func (d *desk) refuse(ctx context.Context, offer apiclient.ShareVisit, why error) {
	refusal := apiclient.ShareRefusedBusy
	if errors.Is(why, errWrongSecret) {
		refusal = apiclient.ShareRefusedSecret
	}
	_ = d.link.API.AnswerShareVisit(ctx, d.id, offer.Visit, apiclient.ShareAnswer{Refused: refusal})
}

func (d *desk) leave(s *seat) {
	d.mu.Lock()
	if d.current == s {
		d.current = nil
	}
	d.mu.Unlock()
	close(s.left)
}

func (d *desk) endUnlessDownloading() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.current != nil && !d.current.downloading {
		d.current.cancel(nil)
	}
}

func (d *desk) host(ctx context.Context, s *seat, offer apiclient.ShareVisit) {
	l := d.link
	engine, stun, waits := settings(), []string{stunServer}, defaultLimits
	if l.engine != nil {
		engine, stun = *l.engine, l.stun
	}
	if l.limits != (limits{}) {
		waits = l.limits
	}
	v, err := newVisit(l.File, waits, engine, stun)
	if err != nil {
		log.Printf("share link: opening a visit: %v", err)
		return
	}
	sdp, err := v.answer(ctx, offer.SDP)
	if err == nil {
		err = l.API.AnswerShareVisit(ctx, d.id, offer.Visit, apiclient.ShareAnswer{SDP: sdp, MAC: d.secret.answerMAC(offer.SDP, sdp)})
	}
	if err != nil {
		// The browser gave up waiting or sent what WebRTC can't read; it hears nothing.
		_ = v.pc.Close()
		return
	}
	if l.Events.Opened != nil {
		v.onOpened = l.Events.Opened
	}
	if l.Events.Progress != nil {
		v.onProgress = l.Events.Progress
	}
	v.onStarted = func() {
		d.mu.Lock()
		s.downloading = true
		d.mu.Unlock()
		if l.Events.Started != nil {
			l.Events.Started()
		}
	}
	result := v.run(ctx)
	if l.Events.Ended != nil {
		l.Events.Ended(result)
	}
}
