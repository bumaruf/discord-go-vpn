package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transfer"
	"github.com/bumaruf/discord-go-vpn/internal/transferflow"
	"github.com/bumaruf/discord-go-vpn/internal/transferflow/transferflowtest"
)

// transferApp is a signed-in app on the role's side of srv's transfer. With rooms, the room
// network is up and the service reaches every pair directly.
func transferApp(t *testing.T, srv *transferflowtest.Server, role string, link *transferflowtest.Link, rooms bool) (*App, *recorder, *fakeService) {
	t.Helper()
	app, rec, svc := newApp(t, Settings{})
	app.mu.Lock()
	app.loggedIn, app.session = true, apiclient.Session{Server: "x", Token: "gvs_ok"}
	app.flow = transferflow.Flow{
		API: srv.API(role), Listen: link.Listen, Dial: link.Dial,
		EventsRetry: 5 * time.Millisecond, KeepAlive: 10 * time.Millisecond, DirectTimeout: time.Second,
	}
	app.mu.Unlock()
	if rooms {
		connected := control.RoomsStatus{State: roomsupervisor.StateConnected}
		svc.send(t, control.Event{Rooms: &connected})
		eventually(t, func() bool { return app.State().Network.State == NetworkConnected })
		go func() {
			for req := range svc.requests {
				if req.Op == control.OpPairSet {
					st := connected
					st.DirectPairs = []string{req.Pair.ID}
					_ = svc.conn.Send(control.Event{Rooms: &st})
				}
			}
		}()
	}
	return app, rec, svc
}

// counterpart is the other PC, running the flow the CLI runs.
func counterpart(srv *transferflowtest.Server, role string, link *transferflowtest.Link) *transferflow.Flow {
	return &transferflow.Flow{
		API: srv.API(role), Pairs: &transferflowtest.Pairs{}, Listen: link.Listen, Dial: link.Dial,
		EventsRetry: 5 * time.Millisecond, KeepAlive: 10 * time.Millisecond, DirectTimeout: time.Second,
	}
}

func dragged(t *testing.T, files map[string]string) []string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "fotos")
	for name, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return []string{dir}
}

func (a *App) transferNamed(id string) Transfer {
	for _, tr := range a.Transfers() {
		if tr.ID == id {
			return tr
		}
	}
	return Transfer{}
}

func waitStage(t *testing.T, app *App, id, stage string) Transfer {
	t.Helper()
	eventually(t, func() bool { return app.transferNamed(id).Stage == stage })
	return app.transferNamed(id)
}

func TestTheAppSendsDraggedFilesToTheReceiver(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, rec, _ := transferApp(t, srv, apiclient.TransferSender, link, true)

	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um", "b/c.jpg": "dois"}), false)
	if err != nil {
		t.Fatal(err)
	}
	if offer.Stage != StageOffered || offer.Code != "1234" || offer.Files != 2 || offer.Bytes != 6 || offer.Role != apiclient.TransferSender {
		t.Fatalf("offer = %+v", offer)
	}
	if list, ok := rec.last(EventTransfers); !ok || len(list.([]Transfer)) != 1 {
		t.Fatalf("transfers event = %+v", list)
	}

	receiver := counterpart(srv, apiclient.TransferReceiver, link)
	claimed, err := receiver.Claim(context.Background(), offer.Code)
	if err != nil {
		t.Fatal(err)
	}
	if tr := waitStage(t, app, offer.ID, StageClaimed); tr.Peer != "bia" || tr.Code != "" {
		t.Errorf("claimed = %+v, want bia without the spent code", tr)
	}
	dir := t.TempDir()
	if _, err := receiver.Receive(context.Background(), claimed.ID, dir); err != nil {
		t.Fatal(err)
	}
	done := waitStage(t, app, offer.ID, StageDone)
	if done.Progress == nil || done.Progress.Done != 6 || done.Progress.Total != 6 || done.Error != "" {
		t.Errorf("done = %+v", done)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "fotos", "b", "c.jpg")); string(got) != "dois" {
		t.Errorf("b/c.jpg = %q", got)
	}
}

func TestTheAppReceivesOnlyOnceThePersonAccepts(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, _ := transferApp(t, srv, apiclient.TransferReceiver, link, true)
	sender := counterpart(srv, apiclient.TransferSender, link)
	bundlePaths := dragged(t, map[string]string{"a.jpg": "um"})
	b, err := transfer.Collect(bundlePaths)
	if err != nil {
		t.Fatal(err)
	}
	offer, err := sender.Offer(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	sent := make(chan error, 1)
	go func() { sent <- sender.Send(context.Background(), offer, b) }()

	claimed, err := app.ClaimTransfer(" 1234 ", false)
	if err != nil {
		t.Fatal(err)
	}
	if claimed.Stage != StageClaimed || claimed.Peer != "bia" || claimed.Files != 1 || claimed.Role != apiclient.TransferReceiver {
		t.Fatalf("claimed = %+v", claimed)
	}
	time.Sleep(50 * time.Millisecond)
	if st := srv.State(); st != apiclient.TransferClaimed {
		t.Fatalf("server state %q before the accept, want claimed", st)
	}

	if err := app.AcceptTransfer(claimed.ID); err != nil {
		t.Fatal(err)
	}
	done := waitStage(t, app, claimed.ID, StageDone)
	home, _ := os.UserHomeDir()
	want := transferflow.SaveDir(home)
	if done.Dir != want || len(done.Saved) != 1 || done.Saved[0] != "fotos" {
		t.Errorf("done = %+v, want fotos in %s", done, want)
	}
	if got, _ := os.ReadFile(filepath.Join(want, "fotos", "a.jpg")); string(got) != "um" {
		t.Errorf("a.jpg = %q", got)
	}
	select {
	case err := <-sent:
		if err != nil {
			t.Errorf("Send = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the sender never finished")
	}
}

// The room interface comes up for a transfer only after the person said yes.
func TestTransfersTurnTheRoomNetworkOnOnlyWhenAsked(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, svc := transferApp(t, srv, apiclient.TransferSender, link, false)
	eventually(t, func() bool { return app.State().Network.State == NetworkOff })
	paths := dragged(t, map[string]string{"a.jpg": "um"})

	if _, err := app.SendFiles(paths, false); !errors.Is(err, errRoomsOff) {
		t.Fatalf("SendFiles = %v, want errRoomsOff", err)
	}
	if _, err := app.ClaimTransfer("1234", false); !errors.Is(err, errRoomsOff) {
		t.Fatalf("ClaimTransfer = %v, want errRoomsOff", err)
	}
	select {
	case req := <-svc.requests:
		t.Fatalf("asked the service %+v without the person's yes", req)
	case <-time.After(50 * time.Millisecond):
	}
	if st := srv.State(); st != "" {
		t.Fatalf("the server has a transfer in %q", st)
	}

	result := make(chan Transfer, 1)
	go func() {
		tr, err := app.SendFiles(paths, true)
		if err != nil {
			t.Error(err)
		}
		result <- tr
	}()
	if req := svc.next(t); req.Op != control.OpRoomsUp {
		t.Fatalf("request = %+v, want rooms up", req)
	}
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnecting}})
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnected}})
	select {
	case tr := <-result:
		if tr.Stage != StageOffered {
			t.Errorf("offer = %+v", tr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SendFiles never offered once the rooms came up")
	}
}

func TestATransferBringsBackARoomNetworkWaitingToReconnect(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, svc := transferApp(t, srv, apiclient.TransferSender, link, false)
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateRetrying}})
	eventually(t, func() bool { return app.State().Network.State == NetworkRetrying })

	sent := make(chan error, 1)
	go func() {
		_, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}), false)
		sent <- err
	}()
	if req := svc.next(t); req.Op != control.OpRoomsRefresh {
		t.Fatalf("request = %+v, want the rooms refreshed", req)
	}
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnected}})
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
}

func TestCancellingASendEndsItOnTheServer(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, _ := transferApp(t, srv, apiclient.TransferSender, link, true)
	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}), false)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.CancelTransfer(offer.ID); err != nil {
		t.Fatal(err)
	}
	if tr := waitStage(t, app, offer.ID, StageCancelled); tr.Error != "" {
		t.Errorf("cancelled = %+v, want no error", tr)
	}
	eventually(t, func() bool { return srv.State() == apiclient.TransferCancelled })

	app.DismissTransfer(offer.ID)
	if n := len(app.Transfers()); n != 0 {
		t.Errorf("%d transfers left after dismissing", n)
	}
}

func TestADeclinedOfferTellsTheSender(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, _ := transferApp(t, srv, apiclient.TransferSender, link, true)
	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}), false)
	if err != nil {
		t.Fatal(err)
	}
	receiver := counterpart(srv, apiclient.TransferReceiver, link)
	if _, err := receiver.Claim(context.Background(), offer.Code); err != nil {
		t.Fatal(err)
	}
	if err := receiver.Decline(context.Background(), offer.ID); err != nil {
		t.Fatal(err)
	}
	if tr := waitStage(t, app, offer.ID, StageFailed); tr.Error != transferflow.ErrDeclined.Error() {
		t.Errorf("failed = %+v", tr)
	}
}

func TestDecliningAnOfferTellsTheServerAndForgetsIt(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, _ := transferApp(t, srv, apiclient.TransferReceiver, link, true)
	b, err := transfer.Collect(dragged(t, map[string]string{"a.jpg": "um"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := counterpart(srv, apiclient.TransferSender, link).Offer(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	claimed, err := app.ClaimTransfer("1234", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.DeclineTransfer(claimed.ID); err != nil {
		t.Fatal(err)
	}
	if st := srv.State(); st != apiclient.TransferCancelled {
		t.Errorf("server state %q, want cancelled", st)
	}
	if n := len(app.Transfers()); n != 0 {
		t.Errorf("%d transfers left after declining", n)
	}
}

// The service drops the pairs with the app's connection: a transfer can't outlive it.
func TestLosingTheServiceEndsTheTransfer(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, svc := transferApp(t, srv, apiclient.TransferSender, link, true)
	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}), false)
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.conn.Close()
	if tr := waitStage(t, app, offer.ID, StageFailed); tr.Error != transferflow.ErrServiceGone.Error() {
		t.Errorf("failed = %+v", tr)
	}
	eventually(t, func() bool { st := srv.State(); return st != apiclient.TransferOpen })
}

// Closing the app ends its offers on the server, so the other side hears now.
func TestClosingTheAppEndsItsTransfersOnTheServer(t *testing.T) {
	sendSrv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	sender, _, _ := transferApp(t, sendSrv, apiclient.TransferSender, link, true)
	if _, err := sender.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}), false); err != nil {
		t.Fatal(err)
	}
	sender.Stop()
	if st := sendSrv.State(); st != apiclient.TransferCancelled {
		t.Errorf("offer left %q, want cancelled", st)
	}

	recvSrv := transferflowtest.NewServer()
	receiver, _, _ := transferApp(t, recvSrv, apiclient.TransferReceiver, link, true)
	b, err := transfer.Collect(dragged(t, map[string]string{"a.jpg": "um"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := counterpart(recvSrv, apiclient.TransferSender, link).Offer(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	if _, err := receiver.ClaimTransfer("1234", false); err != nil {
		t.Fatal(err)
	}
	receiver.Stop()
	if st := recvSrv.State(); st != apiclient.TransferCancelled {
		t.Errorf("claimed offer left %q, want declined", st)
	}
}

func TestTheAppSaysWhyATransferFailed(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, _ := transferApp(t, srv, apiclient.TransferSender, link, true)
	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}), false)
	if err != nil {
		t.Fatal(err)
	}
	srv.SetState(apiclient.TransferExpired)
	if tr := waitStage(t, app, offer.ID, StageFailed); tr.Error != transferflow.ErrExpired.Error() {
		t.Errorf("expired = %+v", tr)
	}
}

// A service that never reaches the other PC directly fails the transfer with the agreed
// message, and cancelling while it looks stops it as cancelled instead.
func TestWithoutADirectPathTheReceiverSaysSo(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
		app, _, svc := transferApp(t, srv, apiclient.TransferReceiver, link, false)
		svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnected}})
		eventually(t, func() bool { return app.State().Network.State == NetworkConnected })
		b, err := transfer.Collect(dragged(t, map[string]string{"a.jpg": "um"}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := counterpart(srv, apiclient.TransferSender, link).Offer(context.Background(), b); err != nil {
			t.Fatal(err)
		}
		claimed, err := app.ClaimTransfer("1234", false)
		if err != nil {
			t.Fatal(err)
		}
		if err := app.AcceptTransfer(claimed.ID); err != nil {
			t.Fatal(err)
		}
		if req := svc.next(t); req.Op != control.OpPairSet {
			t.Fatalf("request = %+v, want the pair", req)
		}
		if !cancel {
			if tr := waitStage(t, app, claimed.ID, StageFailed); tr.Error != transferflow.ErrNoDirectPath.Error() {
				t.Errorf("failed = %+v", tr)
			}
			continue
		}
		if err := app.CancelTransfer(claimed.ID); err != nil {
			t.Fatal(err)
		}
		waitStage(t, app, claimed.ID, StageCancelled)
		eventually(t, func() bool { return srv.State() == apiclient.TransferCancelled })
	}
}

// The receiver's card hears that the offer ended while the person decides, without a click.
func TestTheReceiversCardSaysWhenTheOfferEnds(t *testing.T) {
	for name, tc := range map[string]struct {
		end  func(srv *transferflowtest.Server)
		want error
	}{
		"sender cancelled": {func(srv *transferflowtest.Server) {
			_, _ = srv.API(apiclient.TransferSender).CloseTransfer(context.Background(), "t1", apiclient.TransferCancelled)
		}, transferflow.ErrOfferCancelled},
		"expired": {func(srv *transferflowtest.Server) { srv.SetState(apiclient.TransferExpired) }, transferflow.ErrOfferExpired},
	} {
		srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
		app, _, _ := transferApp(t, srv, apiclient.TransferReceiver, link, true)
		b, err := transfer.Collect(dragged(t, map[string]string{"a.jpg": "um"}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := counterpart(srv, apiclient.TransferSender, link).Offer(context.Background(), b); err != nil {
			t.Fatal(err)
		}
		claimed, err := app.ClaimTransfer("1234", false)
		if err != nil {
			t.Fatal(err)
		}
		eventually(t, func() bool { return srv.Streams() > 0 })
		tc.end(srv)
		if tr := waitStage(t, app, claimed.ID, StageFailed); tr.Error != tc.want.Error() {
			t.Errorf("%s: card = %+v", name, tr)
		}
		if err := app.AcceptTransfer(claimed.ID); !errors.Is(err, errTransferEnded) {
			t.Errorf("%s: AcceptTransfer on an ended offer = %v", name, err)
		}
	}
}
