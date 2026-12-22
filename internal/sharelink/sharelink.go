// Package sharelink sends a file, or several as one .zip, from this PC to a browser that opens a
// link, straight from one to the other over WebRTC, which provisiond only introduces. A link serves
// one download at a time, for as long as Run runs.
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
	// ErrGone: the link's day is over, or the server restarted and forgot it.
	ErrGone = errors.New("este link não vale mais; gere outro")

	errNoShareLinks = errors.New("o servidor ainda não tem o envio por link")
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
	// Opened: a browser is connected and sees the content's name and size.
	Opened func()
	// Started: it asked for the file.
	Started  func()
	Progress func(sent int64)
	// Ended: the visit is over, and the link waits for the next one.
	Ended func(Result)
}

// Link is one content offered by one link.
type Link struct {
	API     API
	Content Content
	// Site is where the page lives, such as https://shade.bumaruf.dev.
	Site   string
	Events Events

	// Tests set these; zero means the real network and waits.
	engine *webrtc.SettingEngine
	stun   []string
	limits limits
}

// Run opens the link and serves it until ctx ends, which also stops a download under way, or the
// link is over: ErrGone or what the server refused it with.
func (l *Link) Run(ctx context.Context) error {
	secret, err := newSecret()
	if err != nil {
		return err
	}
	created, err := l.API.CreateShareLink(ctx)
	if apiclient.IsNotFound(err) {
		return errNoShareLinks
	}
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

	d := &door{link: l, id: created.ID, secret: secret}
	err = d.serve(ctx)
	// ctx ends the visits by itself; without it, what is being downloaded finishes even if nobody
	// else can open the link.
	d.endUnlessDownloading()
	d.visits.Wait()
	return err
}

// door lets the visits of a link in: one at a time, and a new one takes the place of one that
// hasn't started its download, which may be a page reloaded or left behind.
type door struct {
	link   *Link
	id     string
	secret Secret

	visits sync.WaitGroup

	mu      sync.Mutex
	current *guest
}

type guest struct {
	cancel      context.CancelCauseFunc
	downloading bool
	left        chan struct{}
}

func (d *door) serve(ctx context.Context) error {
	wait := firstRetry
	for {
		offer, ok, err := d.link.API.NextShareVisit(ctx, d.id)
		switch {
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case apiclient.IsNotFound(err):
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
func (d *door) receive(ctx context.Context, offer apiclient.ShareVisit) {
	if !d.secret.signedOffer(offer.SDP, offer.MAC) {
		d.refuse(ctx, offer, apiclient.ShareRefusedSecret)
		return
	}
	d.mu.Lock()
	before := d.current
	if before != nil && before.downloading {
		d.mu.Unlock()
		d.refuse(ctx, offer, apiclient.ShareRefusedBusy)
		return
	}
	visitCtx, cancel := context.WithCancelCause(ctx)
	s := &guest{cancel: cancel, left: make(chan struct{})}
	d.current = s
	d.mu.Unlock()
	if before != nil {
		before.cancel(errReplaced)
	}
	d.visits.Go(func() {
		defer cancel(nil)
		defer d.leave(s)
		d.host(visitCtx, s, before, offer)
	})
}

func (d *door) refuse(ctx context.Context, offer apiclient.ShareVisit, why string) {
	_ = d.link.API.AnswerShareVisit(ctx, d.id, offer.Visit, apiclient.ShareAnswer{Refused: why})
}

func (d *door) leave(s *guest) {
	d.mu.Lock()
	if d.current == s {
		d.current = nil
	}
	d.mu.Unlock()
	close(s.left)
}

func (d *door) endUnlessDownloading() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.current != nil && !d.current.downloading {
		d.current.cancel(nil)
	}
}

// host serves a visit once the one before it, if any, is over.
func (d *door) host(ctx context.Context, s, before *guest, offer apiclient.ShareVisit) {
	l := d.link
	engine, stun, waits := settings(), []string{stunServer}, defaultLimits
	if l.engine != nil {
		engine, stun = *l.engine, l.stun
	}
	if l.limits != (limits{}) {
		waits = l.limits
	}
	answering, cancel := context.WithTimeout(ctx, waits.answer)
	defer cancel()
	if before != nil {
		select {
		case <-before.left:
		case <-answering.Done():
			return
		}
	}
	v, err := newVisit(l.Content, waits, engine, stun)
	if err != nil {
		log.Printf("share link: opening a visit: %v", err)
		d.refuse(answering, offer, apiclient.ShareRefusedFailed)
		return
	}
	sdp, err := v.answer(answering, offer.SDP)
	if err != nil {
		log.Printf("share link: answering a visit: %v", err)
		_ = v.pc.Close()
		d.refuse(answering, offer, apiclient.ShareRefusedFailed)
		return
	}
	answer := apiclient.ShareAnswer{SDP: sdp, MAC: d.secret.answerMAC(offer.SDP, sdp)}
	if l.API.AnswerShareVisit(answering, d.id, offer.Visit, answer) != nil {
		_ = v.pc.Close() // the browser gave up waiting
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
