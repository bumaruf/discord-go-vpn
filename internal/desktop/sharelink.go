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
	// ShareOpened: someone sees the content's name and hasn't asked for it.
	ShareOpened  = "opened"
	ShareSending = "sending"
	// ShareFailed: the link is over without the person asking, and Error says why.
	ShareFailed = "failed"
	// ShareEnded: the person cancelled a download, whose result stays for them to report.
	ShareEnded = "ended"
)

const (
	// progressEvery keeps the progress from flooding the window.
	progressEvery = 200 * time.Millisecond
	// stopTimeout bounds how long closing the app waits for the server to hear the link end.
	stopTimeout = 5 * time.Second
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
	// Files is how many files the .zip holds, or zero for a file sent as it is.
	Files int   `json:"files,omitempty"`
	Sent  int64 `json:"sent"`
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
	// Changed is the file that changed, for the screen and never for the report.
	Changed string `json:"changed,omitempty"`
}

type shareRun struct {
	ShareLink
	cancel       context.CancelFunc
	lastProgress time.Time
}

// CurrentShareLink returns the open share link, or the last one while its end is on the screen.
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

// publishShareLink sends one change at a time, so the window's last one is the current link.
func (a *App) publishShareLink() {
	a.publishingShare.Lock()
	defer a.publishingShare.Unlock()
	a.mu.Lock()
	link := a.shareCopy()
	a.mu.Unlock()
	a.emit.Emit(EventShareLink, link)
}

// StartShareLink makes a link that sends the dragged or picked files and folders to a browser,
// reporting with EventShareLink. It needs neither the room interface nor the service.
func (a *App) StartShareLink(paths []string) error {
	content, err := sharelink.Collect(paths)
	if err != nil {
		return errors.New(errtext.Translate(err))
	}
	a.mu.Lock()
	if err := a.mayTurnOn(); err != nil {
		a.mu.Unlock()
		return err
	}
	if a.shareOpen() {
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
	r := &shareRun{ShareLink: ShareLink{Stage: SharePreparing, Name: content.Name, Size: content.Size, Files: content.Files}, cancel: cancel}
	a.share = r
	link := a.shareLink
	if link.API == nil {
		link.API = a.session.Client()
	}
	a.sharing.Add(1)
	a.mu.Unlock()
	a.publishShareLink()

	link.Content, link.Site, link.Events = content, site, a.shareEvents(r)
	go func() {
		defer a.sharing.Done()
		defer cancel()
		err := link.Run(ctx)
		if ctx.Err() != nil {
			return // whoever closed it already changed the screen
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
				if r.Stage != ShareEnded {
					r.Stage, r.Sent = ShareReady, 0
				}
				if result.Outcome == sharelink.OutcomeLeft {
					return
				}
				r.Last = &ShareResult{
					Outcome: result.Outcome, Bytes: result.Bytes, Seconds: result.Duration.Seconds(),
					Connection: result.Connection, Browser: result.Browser,
					PublicAddress: result.PublicAddress, System: runtime.GOOS, Changed: result.Changed,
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

// shareOpen reports a link that someone may open. Callers hold mu.
func (a *App) shareOpen() bool {
	return a.share != nil && a.share.Stage != ShareFailed && a.share.Stage != ShareEnded
}

// CloseShareLink ends the link. A download it cancels stays on the screen with its result, until
// closed again as a link that failed.
func (a *App) CloseShareLink() {
	a.mu.Lock()
	r := a.share
	sending := r != nil && r.Stage == ShareSending
	if sending {
		r.Stage, r.URL = ShareEnded, ""
		r.cancel()
	}
	a.mu.Unlock()
	if sending {
		a.publishShareLink()
		return
	}
	a.dropShareLink()
	a.reopenAfterShare()
}

// dropShareLink ends the link and leaves nothing of it.
func (a *App) dropShareLink() {
	a.mu.Lock()
	r := a.share
	a.share = nil
	a.mu.Unlock()
	if r != nil {
		r.cancel()
	}
	a.publishShareLink()
}

// Stop ends the link as the app closes, so whoever has it hears now that it is over.
func (a *App) Stop() {
	a.dropShareLink()
	done := make(chan struct{})
	go func() {
		a.sharing.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(stopTimeout):
	}
}
