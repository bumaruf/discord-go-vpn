package desktop

import (
	"context"
	"errors"
	"runtime"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/sharelink"
)

// Stages of a share link, as the window draws them.
const (
	SharePreparing = "preparing"
	// ShareReady: the link waits for someone to open it.
	ShareReady = "ready"
	// ShareOpened: someone sees the file's name and hasn't asked for it.
	ShareOpened  = "opened"
	ShareSending = "sending"
	// ShareFailed: the link is over without the person asking, and Error says why.
	ShareFailed = "failed"
)

var (
	errOneShareLink = errors.New("um link por vez: encerre este para criar outro")
	errNoSharePage  = errors.New("o envio por link só funciona no servidor oficial do Shade")
)

// ShareLink is the share link this app has open.
type ShareLink struct {
	Stage     string `json:"stage"`
	URL       string `json:"url,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Sent      int64  `json:"sent"`
	// Last is how the last visit ended, until the next download starts.
	Last  *ShareResult `json:"last,omitempty"`
	Error string       `json:"error,omitempty"`
}

// ShareResult is sharelink.Result for the person's report.
type ShareResult struct {
	Outcome       sharelink.Outcome    `json:"outcome"`
	Bytes         int64                `json:"bytes"`
	Seconds       float64              `json:"seconds"`
	Connection    sharelink.Connection `json:"connection,omitempty"`
	Browser       string               `json:"browser,omitempty"`
	PublicAddress bool                 `json:"public_address"`
	System        string               `json:"system"`
}

type shareRun struct {
	ShareLink
	cancel       context.CancelFunc
	lastProgress time.Time
}

// CurrentShareLink returns the open share link, or the one that failed, until CloseShareLink.
func (a *App) CurrentShareLink() *ShareLink {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.shareCopy()
}

// shareCopy is what the window gets. Callers hold mu.
func (a *App) shareCopy() *ShareLink {
	if a.share == nil {
		return nil
	}
	link := a.share.ShareLink
	return &link
}

func (a *App) publishShareLink() {
	a.mu.Lock()
	link := a.shareCopy()
	a.mu.Unlock()
	a.emit.Emit(EventShareLink, link)
}

// StartShareLink makes a link that sends one file to a browser, reporting with EventShareLink. It
// needs neither the room interface nor the service.
func (a *App) StartShareLink(path string) error {
	file, err := sharelink.OpenFile(path)
	if err != nil {
		return errors.New(errtext.Translate(err))
	}
	a.mu.Lock()
	if err := a.mayTurnOn(); err != nil {
		a.mu.Unlock()
		return err
	}
	if a.share != nil && a.share.Stage != ShareFailed {
		a.mu.Unlock()
		return errOneShareLink
	}
	server, err := apiclient.BaseURL(a.session.Server)
	site := apiclient.SiteFor(server)
	if err != nil || site == "" {
		a.mu.Unlock()
		return errNoSharePage
	}
	ctx, cancel := context.WithCancel(a.ctx)
	r := &shareRun{ShareLink: ShareLink{Stage: SharePreparing, Name: file.Name, Size: file.Size}, cancel: cancel}
	a.share = r
	link := a.shareLink
	if link.API == nil {
		link.API = a.session.Client()
	}
	a.flows.Add(1)
	a.mu.Unlock()
	a.publishShareLink()

	link.File, link.Site, link.Events = file, site, a.shareEvents(r)
	go func() {
		defer a.flows.Done()
		defer cancel()
		err := link.Run(ctx)
		if ctx.Err() != nil {
			return // CloseShareLink already took it off the screen
		}
		text := a.failed(err).Error()
		a.updateShare(r, func(r *shareRun) { r.Stage, r.Error, r.URL = ShareFailed, text, "" })
	}()
	return nil
}

// updateShare changes r while it is still the open link.
func (a *App) updateShare(r *shareRun, change func(*shareRun)) {
	a.mu.Lock()
	current := a.share == r
	if current {
		change(r)
	}
	a.mu.Unlock()
	if current {
		a.publishShareLink()
	}
}

func (a *App) shareEvents(r *shareRun) sharelink.Events {
	return sharelink.Events{
		Ready: func(url string, expiresAt time.Time) {
			a.updateShare(r, func(r *shareRun) {
				r.Stage, r.URL, r.ExpiresAt = ShareReady, url, expiresAt.UTC().Format(time.RFC3339)
			})
		},
		Opened: func() { a.updateShare(r, func(r *shareRun) { r.Stage = ShareOpened }) },
		Started: func() {
			a.updateShare(r, func(r *shareRun) { r.Stage, r.Sent, r.Last = ShareSending, 0, nil })
		},
		Progress: func(sent int64) { a.shareProgress(r, sent) },
		Ended: func(result sharelink.Result) {
			a.updateShare(r, func(r *shareRun) {
				r.Stage, r.Sent = ShareReady, 0
				if result.Outcome == sharelink.OutcomeLeft {
					return
				}
				r.Last = &ShareResult{
					Outcome: result.Outcome, Bytes: result.Bytes, Seconds: result.Duration.Seconds(),
					Connection: result.Connection, Browser: result.Browser,
					PublicAddress: result.PublicAddress, System: runtime.GOOS,
				}
			})
		},
	}
}

func (a *App) shareProgress(r *shareRun, sent int64) {
	a.mu.Lock()
	r.Sent = sent
	now := time.Now()
	due := sent == r.Size || now.Sub(r.lastProgress) >= progressEvery
	if due {
		r.lastProgress = now
	}
	a.mu.Unlock()
	if due {
		a.publishShareLink()
	}
}

// CloseShareLink ends the link and a download under way, or takes a failed one off the screen.
func (a *App) CloseShareLink() {
	a.mu.Lock()
	r := a.share
	a.share = nil
	a.mu.Unlock()
	if r == nil {
		return
	}
	r.cancel()
	a.publishShareLink()
}
