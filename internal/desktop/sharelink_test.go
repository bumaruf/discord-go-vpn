package desktop

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/sharelink"
)

// shareServer is provisiond with one share link nobody opens.
type shareServer struct {
	createErr error
	gone      chan struct{}
	deleted   chan string
}

func newShareServer() *shareServer {
	return &shareServer{gone: make(chan struct{}), deleted: make(chan string, 1)}
}

func (s *shareServer) CreateShareLink(context.Context) (apiclient.ShareLink, error) {
	return apiclient.ShareLink{ID: "l1", ExpiresAt: "2099-12-23T18:00:00Z"}, s.createErr
}

func (s *shareServer) DeleteShareLink(_ context.Context, id string) error {
	s.deleted <- id
	return nil
}

func (s *shareServer) NextShareVisit(ctx context.Context, _ string) (apiclient.ShareVisit, bool, error) {
	select {
	case <-ctx.Done():
		return apiclient.ShareVisit{}, false, ctx.Err()
	case <-s.gone:
		return apiclient.ShareVisit{}, false, &apiclient.Error{Status: http.StatusNotFound}
	}
}

func (s *shareServer) AnswerShareVisit(context.Context, string, string, apiclient.ShareAnswer) error {
	return nil
}

func shareApp(t *testing.T, srv *shareServer) (*App, *recorder) {
	t.Helper()
	app, rec, _ := newApp(t, Settings{})
	app.mu.Lock()
	app.loggedIn, app.session = true, apiclient.Session{Server: apiclient.DefaultServer, Token: "gvs_ok"}
	app.shareLink.API = srv
	app.mu.Unlock()
	return app, rec
}

func aFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "trailer.mp4")
	if err := os.WriteFile(path, []byte("dois mil"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (a *App) shareStage() string {
	if link := a.CurrentShareLink(); link != nil {
		return link.Stage
	}
	return ""
}

func startedShare(t *testing.T, app *App) *ShareLink {
	t.Helper()
	if err := app.StartShareLink([]string{aFile(t)}); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return app.shareStage() == ShareReady })
	return app.CurrentShareLink()
}

func TestAShareLinkWaitsUntilItIsClosed(t *testing.T) {
	srv := newShareServer()
	app, rec := shareApp(t, srv)
	link := startedShare(t, app)
	if !strings.HasPrefix(link.URL, "https://shade.bumaruf.dev/share#l1.") || link.Name != "trailer.mp4" || link.Size != 8 || link.ExpiresAt != "2099-12-23T18:00:00Z" {
		t.Errorf("link = %+v", link)
	}
	if err := app.StartShareLink([]string{aFile(t)}); err != errOneShareLink {
		t.Errorf("a second link = %v", err)
	}
	app.CloseShareLink()
	if id := <-srv.deleted; id != "l1" {
		t.Errorf("deleted %q", id)
	}
	if last, _ := rec.last(EventShareLink); last.(*ShareLink) != nil {
		t.Errorf("the window was told %+v, want no link", last)
	}
	startedShare(t, app)
}

func TestAFolderGoesInTheLinkAsAZip(t *testing.T) {
	app, _ := shareApp(t, newShareServer())
	first, second := aFile(t), aFile(t)
	if err := app.StartShareLink([]string{first, second}); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return app.shareStage() == ShareReady })
	if link := app.CurrentShareLink(); link.Name != "arquivos.zip" || link.Files != 2 || link.Size <= 16 {
		t.Errorf("link = %+v", link)
	}
}

func TestTheWindowFollowsAShareLinksVisits(t *testing.T) {
	app, _ := shareApp(t, newShareServer())
	startedShare(t, app)
	app.mu.Lock()
	run := app.share
	app.mu.Unlock()
	events := app.shareEvents(run)

	events.Opened()
	if got := app.shareStage(); got != ShareOpened {
		t.Errorf("opened: %q", got)
	}
	events.Ended(sharelink.Result{Outcome: sharelink.OutcomeLeft})
	if link := app.CurrentShareLink(); link.Stage != ShareReady || link.Last != nil {
		t.Errorf("after someone only looked: %+v", link)
	}
	events.Started()
	events.Progress(8)
	if link := app.CurrentShareLink(); link.Stage != ShareSending || link.Sent != 8 {
		t.Errorf("sending: %+v", link)
	}
	events.Ended(sharelink.Result{Outcome: sharelink.OutcomeDone, Bytes: 8, Duration: 2 * time.Second, Connection: sharelink.ConnectionInternetIPv4, Browser: "Chrome 143, Windows"})
	link := app.CurrentShareLink()
	if link.Stage != ShareReady || link.URL == "" || link.Last == nil || link.Last.Outcome != sharelink.OutcomeDone || link.Last.Seconds != 2 {
		t.Errorf("after a download the link is %+v, %+v", link, link.Last)
	}

	events.Started()
	app.CloseShareLink()
	events.Ended(sharelink.Result{Outcome: sharelink.OutcomeCancelled, Bytes: 4})
	if link := app.CurrentShareLink(); link.Stage != ShareEnded || link.URL != "" || link.Last == nil || link.Last.Bytes != 4 {
		t.Errorf("after cancelling the download: %+v", link)
	}
	app.CloseShareLink()
	events.Opened()
	if app.CurrentShareLink() != nil {
		t.Error("a late event brought the closed link back")
	}
}

func TestAShareLinkThatFailsSaysWhy(t *testing.T) {
	t.Run("the server forgot it", func(t *testing.T) {
		srv := newShareServer()
		app, _ := shareApp(t, srv)
		startedShare(t, app)
		close(srv.gone)
		eventually(t, func() bool { return app.shareStage() == ShareFailed })
		if link := app.CurrentShareLink(); link.Error != sharelink.ErrGone.Error() || link.URL != "" {
			t.Errorf("link = %+v", link)
		}
	})
	t.Run("the server is older", func(t *testing.T) {
		srv := newShareServer()
		srv.createErr = &apiclient.Error{Status: http.StatusNotFound, Message: "404 page not found"}
		app, _ := shareApp(t, srv)
		if err := app.StartShareLink([]string{aFile(t)}); err != nil {
			t.Fatal(err)
		}
		eventually(t, func() bool { return app.shareStage() == ShareFailed })
		if got := app.CurrentShareLink().Error; got != "o servidor ainda não tem o envio por link" {
			t.Errorf("error = %q", got)
		}
		srv.createErr = nil
		startedShare(t, app)
	})
	t.Run("before it starts", func(t *testing.T) {
		app, _ := shareApp(t, newShareServer())
		if err := app.StartShareLink([]string{t.TempDir()}); err == nil || !strings.Contains(err.Error(), "não há arquivos") {
			t.Errorf("an empty folder = %v", err)
		}
		if err := app.StartShareLink([]string{"/nao/existe"}); err == nil || strings.Contains(err.Error(), "no such file") {
			t.Errorf("a missing file = %v", err)
		}
		app.mu.Lock()
		app.session.Server = "other.example"
		app.mu.Unlock()
		if err := app.StartShareLink([]string{aFile(t)}); err != errNoSharePage {
			t.Errorf("another server = %v", err)
		}
	})
}

// slowEmitter holds the event that says "sending" while the link closes.
type slowEmitter struct {
	recorder
	held, release chan struct{}
}

func (e *slowEmitter) Emit(name string, data any) {
	if link, ok := data.(*ShareLink); ok && link != nil && link.Stage == ShareSending {
		close(e.held)
		<-e.release
	}
	e.recorder.Emit(name, data)
}

func TestTheWindowsLastWordOnAShareLinkIsTheCurrentOne(t *testing.T) {
	app, _ := shareApp(t, newShareServer())
	startedShare(t, app)
	slow := &slowEmitter{held: make(chan struct{}), release: make(chan struct{})}
	app.mu.Lock()
	run := app.share
	app.emit = slow
	app.mu.Unlock()
	go app.shareEvents(run).Started()
	<-slow.held
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		app.dropShareLink()
	}()
	eventually(t, func() bool { return app.CurrentShareLink() == nil })
	close(slow.release)
	<-closed
	if last, _ := slow.last(EventShareLink); last.(*ShareLink) != nil {
		t.Errorf("the window still shows %+v", last)
	}
}

func TestAReopenWaitsForTheShareLink(t *testing.T) {
	win := newFakeWindow(true)
	app, _ := windowApp(t, "v2.0.0", win)
	app.mu.Lock()
	app.share = &shareRun{ShareLink: ShareLink{Stage: ShareReady}, cancel: func() {}}
	app.mu.Unlock()
	if app.reopenFor("v2.0.1") {
		t.Error("the window reopened over an open link")
	}
	win.none(t)
	app.CloseShareLink()
	win.next(t)
}

func TestSigningOutAndClosingTheAppEndTheShareLink(t *testing.T) {
	for name, end := range map[string]func(*App){"signed out": (*App).signedOut, "closed": (*App).Stop} {
		t.Run(name, func(t *testing.T) {
			srv := newShareServer()
			app, _ := shareApp(t, srv)
			startedShare(t, app)
			end(app)
			select {
			case <-srv.deleted:
			case <-time.After(5 * time.Second):
				t.Error("the server never heard the link end")
			}
		})
	}
}
