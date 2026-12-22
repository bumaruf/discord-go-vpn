package desktop

import (
	"context"
	"errors"
	"fmt"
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

	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um", "b/c.jpg": "dois"}))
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

	claimed, err := app.ClaimTransfer(" 1234 ")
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

func TestTransfersBringTheRoomInterfaceUpKeepingTheRoomsTurnedOff(t *testing.T) {
	paths := dragged(t, map[string]string{"a.jpg": "um"})
	for name, tc := range map[string]struct {
		role  string
		start func(app *App) (Transfer, error)
		stage string
	}{
		"send":    {apiclient.TransferSender, func(app *App) (Transfer, error) { return app.SendFiles(paths) }, StageOffered},
		"receive": {apiclient.TransferReceiver, func(app *App) (Transfer, error) { return app.ClaimTransfer("1234") }, StageClaimed},
	} {
		t.Run(name, func(t *testing.T) {
			srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
			app, _, svc := transferApp(t, srv, tc.role, link, false)
			app.mu.Lock()
			app.session.Account.ID = "ana"
			app.settings.RoomsOff = map[string][]string{"ana": {"x", "y"}}
			app.mu.Unlock()
			eventually(t, func() bool { return app.State().Network.State == NetworkOff })
			if tc.role == apiclient.TransferReceiver {
				if _, err := srv.API(apiclient.TransferSender).CreateTransfer(context.Background(), 1, 2); err != nil {
					t.Fatal(err)
				}
			}

			type started struct {
				Transfer
				err error
			}
			result := make(chan started, 1)
			go func() {
				tr, err := tc.start(app)
				result <- started{tr, err}
			}()
			svc.expect(t, control.OpRoomsUp, "x", "y")
			svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnecting}})
			svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnected}})
			select {
			case got := <-result:
				if got.err != nil || got.Stage != tc.stage {
					t.Errorf("started = %+v, %v, want %s", got.Transfer, got.err, tc.stage)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the transfer never started once the room interface came up")
			}
			assertRoomsOff(t, app, "x", "y")
		})
	}
}

func TestTheRoomInterfaceLosesThePairWhenTheTransferEnds(t *testing.T) {
	ctx := context.Background()
	for role, accepted := range map[string]func(t *testing.T, app *App, other *transferflow.Flow, stage string) (id string){
		apiclient.TransferSender: func(t *testing.T, app *App, other *transferflow.Flow, stage string) string {
			offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := other.Claim(ctx, offer.Code); err != nil {
				t.Fatal(err)
			}
			if stage == StageDone {
				dir := t.TempDir()
				go func() { _, _ = other.Receive(ctx, offer.ID, dir) }()
			} else if _, err := other.API.AcceptTransfer(ctx, offer.ID); err != nil {
				t.Fatal(err)
			}
			return offer.ID
		},
		apiclient.TransferReceiver: func(t *testing.T, app *App, other *transferflow.Flow, stage string) string {
			b, err := transfer.Collect(dragged(t, map[string]string{"a.jpg": "um"}))
			if err != nil {
				t.Fatal(err)
			}
			offer, err := other.Offer(ctx, b)
			if err != nil {
				t.Fatal(err)
			}
			if stage == StageDone {
				go func() { _ = other.Send(ctx, offer, b) }()
			}
			if _, err := app.ClaimTransfer(offer.Code); err != nil {
				t.Fatal(err)
			}
			if err := app.AcceptTransfer(offer.ID); err != nil {
				t.Fatal(err)
			}
			return offer.ID
		},
	} {
		for _, stage := range []string{StageDone, StageFailed, StageCancelled} {
			t.Run(role+" "+stage, func(t *testing.T) {
				srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
				app, _, svc := transferApp(t, srv, role, link, false)
				svc.roomsStatus(t, app, roomsupervisor.StateConnected, NetworkConnected)
				otherRole := apiclient.TransferReceiver
				if role == otherRole {
					otherRole = apiclient.TransferSender
				}
				id := accepted(t, app, counterpart(srv, otherRole, link), stage)

				if req := svc.next(t); req.Op != control.OpPairSet || req.Pair.ID != id {
					t.Fatalf("request = %+v, want the pair", req)
				}
				svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnected, DirectPairs: []string{id}}})
				switch stage {
				case StageFailed:
					waitStage(t, app, id, StageMoving)
					srv.SetState(apiclient.TransferFailed)
				case StageCancelled:
					waitStage(t, app, id, StageMoving)
					if err := app.CancelTransfer(id); err != nil {
						t.Fatal(err)
					}
				}
				svc.expectPairRemoved(t, id)
				waitStage(t, app, id, stage)
			})
		}
	}
}

func TestATransferIsRefusedWithoutTheServiceOrRoomsOnTheServer(t *testing.T) {
	const noRooms = "o servidor não tem salas"
	paths := dragged(t, map[string]string{"a.jpg": "um"})
	starts := map[string]func(app *App) error{
		"send":    func(app *App) error { _, err := app.SendFiles(paths); return err },
		"receive": func(app *App) error { _, err := app.ClaimTransfer("1234"); return err },
	}
	for name, start := range starts {
		for state, tc := range map[string]struct {
			become func(t *testing.T, svc *fakeService)
			want   string
		}{
			NetworkUnavailable: {func(t *testing.T, svc *fakeService) {
				svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateUnavailable, LastError: noRooms}})
			}, noRooms},
			NetworkNoService: {func(_ *testing.T, svc *fakeService) { _ = svc.conn.Close() }, errNoService.Error()},
		} {
			for _, known := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s %s known=%v", name, state, known), func(t *testing.T) {
					app, _, svc := transferApp(t, transferflowtest.NewServer(), apiclient.TransferSender, transferflowtest.NewLink(), false)
					eventually(t, func() bool { return app.State().Network.State == NetworkOff })
					refused := make(chan error, 1)
					if known {
						tc.become(t, svc)
						eventually(t, func() bool { return app.State().Network.State == state })
						refused <- start(app)
					} else {
						go func() { refused <- start(app) }()
						svc.expect(t, control.OpRoomsUp)
						tc.become(t, svc)
					}
					select {
					case err := <-refused:
						if err == nil || err.Error() != tc.want {
							t.Errorf("refused with %v, want %q", err, tc.want)
						}
					case <-time.After(5 * time.Second):
						t.Fatal("the transfer still waits for the room interface")
					}
				})
			}
		}
	}
}

func (s *fakeService) expectPairRemoved(t *testing.T, id string) {
	t.Helper()
	if req := s.next(t); req.Op != control.OpPairRemove || req.PairID != id {
		t.Fatalf("request = %+v, want the pair of %s off the interface", req, id)
	}
}

func TestATransferBringsBackARoomNetworkWaitingToReconnect(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, svc := transferApp(t, srv, apiclient.TransferSender, link, false)
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateRetrying}})
	eventually(t, func() bool { return app.State().Network.State == NetworkRetrying })

	sent := make(chan error, 1)
	go func() {
		_, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}))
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
	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}))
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
	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}))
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
	claimed, err := app.ClaimTransfer("1234")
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
	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}))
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
	if _, err := sender.SendFiles(dragged(t, map[string]string{"a.jpg": "um"})); err != nil {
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
	if _, err := receiver.ClaimTransfer("1234"); err != nil {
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
	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}))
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
		claimed, err := app.ClaimTransfer("1234")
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
			svc.expectPairRemoved(t, claimed.ID)
			continue
		}
		if err := app.CancelTransfer(claimed.ID); err != nil {
			t.Fatal(err)
		}
		waitStage(t, app, claimed.ID, StageCancelled)
		svc.expectPairRemoved(t, claimed.ID)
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
		claimed, err := app.ClaimTransfer("1234")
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

func TestTheAppNamesWhatWasDropped(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.jpg", "b.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("um"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	file, other := filepath.Join(dir, "a.jpg"), filepath.Join(dir, "b.jpg")
	folder := dragged(t, map[string]string{"a.jpg": "um", "b/c.jpg": "dois"})[0]
	for name, tc := range map[string]struct {
		paths  []string
		want   string
		folder bool
		files  int
	}{
		"a file":            {[]string{file}, "a.jpg", false, 1},
		"a folder":          {[]string{folder}, "fotos", true, 2},
		"files":             {[]string{file, other}, "", false, 2},
		"a file and folder": {[]string{folder, file}, "", false, 3},
	} {
		t.Run(name, func(t *testing.T) {
			app, _, _ := transferApp(t, transferflowtest.NewServer(), apiclient.TransferSender, transferflowtest.NewLink(), true)
			if _, err := app.SendFiles(tc.paths); err != nil {
				t.Fatal(err)
			}
			if tr := app.Transfers()[0]; tr.Name != tc.want || tr.Folder != tc.folder || tr.Files != tc.files {
				t.Errorf("transfer = %+v, want %q, folder %v, %d files", tr, tc.want, tc.folder, tc.files)
			}
		})
	}
}

func TestTheReceiverLearnsTheNameOnlyOnceTheTransferBegins(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, _ := transferApp(t, srv, apiclient.TransferReceiver, link, true)
	claimed := claimFrom(t, app, counterpart(srv, apiclient.TransferSender, link), dragged(t, map[string]string{"a.jpg": "um", "b.jpg": "dois"}))
	if claimed.Name != "" || claimed.Files != 2 {
		t.Errorf("before accepting = %+v, want 2 files without a name", claimed)
	}
	if err := app.AcceptTransfer(claimed.ID); err != nil {
		t.Fatal(err)
	}
	if done := waitStage(t, app, claimed.ID, StageDone); done.Name != "fotos" || !done.Folder {
		t.Errorf("done = %+v, want the folder fotos", done)
	}
}

// claimFrom offers paths from sender, which then sends them, and claims the code in the app.
func claimFrom(t *testing.T, app *App, sender *transferflow.Flow, paths []string) Transfer {
	t.Helper()
	b, err := transfer.Collect(paths)
	if err != nil {
		t.Fatal(err)
	}
	offer, err := sender.Offer(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = sender.Send(context.Background(), offer, b) }()
	claimed, err := app.ClaimTransfer(offer.Code)
	if err != nil {
		t.Fatal(err)
	}
	return claimed
}

func TestEachSideHoldsOneTransferAtATime(t *testing.T) {
	sendSrv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, _ := transferApp(t, sendSrv, apiclient.TransferSender, link, true)
	paths := dragged(t, map[string]string{"a.jpg": "um"})
	first, err := app.SendFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SendFiles(paths); !errors.Is(err, errStillSending) {
		t.Errorf("a second send = %v, want it refused", err)
	}

	// The fake server knows one transfer, so what the app receives comes from another.
	recvSrv := transferflowtest.NewServer()
	recvSrv.ID = "t2"
	app.mu.Lock()
	app.flow.API = recvSrv.API(apiclient.TransferReceiver)
	app.mu.Unlock()
	claimed := claimFrom(t, app, counterpart(recvSrv, apiclient.TransferSender, link), paths)
	if _, err := app.ClaimTransfer("1234"); !errors.Is(err, errStillReceiving) {
		t.Errorf("a second receive = %v, want it refused", err)
	}
	if err := app.AcceptTransfer(claimed.ID); err != nil {
		t.Fatal(err)
	}
	waitStage(t, app, claimed.ID, StageDone)
	if tr := app.transferNamed(first.ID); tr.Stage != StageOffered {
		t.Errorf("the send while receiving = %+v, want it still offered", tr)
	}

	sendSrv.SetState(apiclient.TransferExpired)
	waitStage(t, app, first.ID, StageFailed)
	app.mu.Lock()
	app.flow.API = sendSrv.API(apiclient.TransferSender)
	app.mu.Unlock()
	if _, err := app.SendFiles(paths); err != nil {
		t.Fatalf("a send after the first one ended = %v", err)
	}
	if list := app.Transfers(); len(list) != 2 || list[1].Stage != StageOffered {
		t.Errorf("transfers = %+v, want the new send in the place of the first", list)
	}
}

// While the room interface comes up there is no offer yet, but the side is taken and the
// person can give up.
func TestATransferWaitingForTheRoomInterfaceShowsAndCancels(t *testing.T) {
	paths := dragged(t, map[string]string{"a.jpg": "um"})
	for role, start := range map[string]func(app *App) (Transfer, error){
		apiclient.TransferSender:   func(app *App) (Transfer, error) { return app.SendFiles(paths) },
		apiclient.TransferReceiver: func(app *App) (Transfer, error) { return app.ClaimTransfer("1234") },
	} {
		t.Run(role, func(t *testing.T) {
			srv := transferflowtest.NewServer()
			app, _, svc := transferApp(t, srv, role, transferflowtest.NewLink(), false)
			eventually(t, func() bool { return app.State().Network.State == NetworkOff })
			type result struct {
				Transfer
				err error
			}
			ended := make(chan result, 1)
			go func() {
				tr, err := start(app)
				ended <- result{tr, err}
			}()
			svc.expect(t, control.OpRoomsUp)
			list := app.Transfers()
			if len(list) != 1 || list[0].Stage != StageStarting {
				t.Fatalf("transfers = %+v, want one starting", list)
			}
			if role == apiclient.TransferSender && list[0].Name != "fotos" {
				t.Errorf("starting = %+v, want the name of what was dropped", list[0])
			}
			if _, err := start(app); err == nil {
				t.Error("a second one on the same side started too")
			}
			if err := app.CancelTransfer(list[0].ID); err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-ended:
				if got.err != nil || got.Stage != StageCancelled {
					t.Errorf("start = %+v, %v, want it cancelled without an error", got.Transfer, got.err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the cancelled transfer still waits for the room interface")
			}
			if st := srv.State(); st != "" {
				t.Errorf("the server heard of it: %q", st)
			}
		})
	}
}

func TestATransferThatCouldNotStartFreesItsSide(t *testing.T) {
	app, _, svc := transferApp(t, transferflowtest.NewServer(), apiclient.TransferSender, transferflowtest.NewLink(), false)
	_ = svc.conn.Close()
	eventually(t, func() bool { return app.State().Network.State == NetworkNoService })
	if _, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"})); err == nil {
		t.Fatal("sent without the service")
	}
	if list := app.Transfers(); len(list) != 0 {
		t.Errorf("transfers = %+v, want none", list)
	}
}

// slowAPI holds the requests that make an offer until release.
type slowAPI struct {
	transferflow.API
	asked, release chan struct{}
}

func (s *slowAPI) hold() { close(s.asked); <-s.release }

func (s *slowAPI) CreateTransfer(ctx context.Context, files int, bytes int64) (apiclient.Transfer, error) {
	s.hold()
	return s.API.CreateTransfer(ctx, files, bytes)
}

func (s *slowAPI) ClaimTransfer(ctx context.Context, code string) (apiclient.Transfer, error) {
	s.hold()
	return s.API.ClaimTransfer(ctx, code)
}

func TestAnOfferThatComesAfterTheCancelIsWithdrawn(t *testing.T) {
	paths := dragged(t, map[string]string{"a.jpg": "um"})
	for role, start := range map[string]func(app *App) (Transfer, error){
		apiclient.TransferSender:   func(app *App) (Transfer, error) { return app.SendFiles(paths) },
		apiclient.TransferReceiver: func(app *App) (Transfer, error) { return app.ClaimTransfer("1234") },
	} {
		t.Run(role, func(t *testing.T) {
			srv := transferflowtest.NewServer()
			app, _, _ := transferApp(t, srv, role, transferflowtest.NewLink(), true)
			if role == apiclient.TransferReceiver {
				if _, err := srv.API(apiclient.TransferSender).CreateTransfer(context.Background(), 1, 2); err != nil {
					t.Fatal(err)
				}
			}
			api := &slowAPI{API: srv.API(role), asked: make(chan struct{}), release: make(chan struct{})}
			app.mu.Lock()
			app.flow.API = api
			app.mu.Unlock()
			cancelled := make(chan Transfer, 1)
			go func() {
				tr, _ := start(app)
				cancelled <- tr
			}()
			<-api.asked
			if err := app.CancelTransfer(app.Transfers()[0].ID); err != nil {
				t.Fatal(err)
			}
			select {
			case tr := <-cancelled:
				if tr.Stage != StageCancelled {
					t.Errorf("start = %+v, want it cancelled", tr)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the cancel waits for the server")
			}
			close(api.release)
			eventually(t, func() bool { return srv.State() == apiclient.TransferCancelled })
		})
	}
}

// The window may still know the transfer by the ID it had before the offer.
func TestCancellingByTheIDFromBeforeTheOfferCancelsIt(t *testing.T) {
	srv := transferflowtest.NewServer()
	app, _, _ := transferApp(t, srv, apiclient.TransferSender, transferflowtest.NewLink(), true)
	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}))
	if err != nil {
		t.Fatal(err)
	}
	if err := app.CancelTransfer("starting-" + apiclient.TransferSender); err != nil {
		t.Fatal(err)
	}
	waitStage(t, app, offer.ID, StageCancelled)
}

func TestSigningOutLeavesNoTransferToTheNextAccount(t *testing.T) {
	srv := transferflowtest.NewServer()
	app, _, _ := transferApp(t, srv, apiclient.TransferSender, transferflowtest.NewLink(), true)
	if _, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"})); err != nil {
		t.Fatal(err)
	}
	app.signedOut()
	if list := app.Transfers(); len(list) != 0 {
		t.Errorf("transfers = %+v, want none", list)
	}
	eventually(t, func() bool { return srv.State() == apiclient.TransferCancelled })
}

// failedSend is a send of paths that the server expired.
func failedSend(t *testing.T, app *App, srv *transferflowtest.Server, paths []string) Transfer {
	t.Helper()
	offer, err := app.SendFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	srv.SetState(apiclient.TransferExpired)
	return waitStage(t, app, offer.ID, StageFailed)
}

func TestAStoppedSendGoesAgainFromTheStartWithTheSameFiles(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, _ := transferApp(t, srv, apiclient.TransferSender, link, true)
	paths := dragged(t, map[string]string{"a.jpg": "um", "b/c.jpg": "dois"})
	failed := failedSend(t, app, srv, paths)
	// Between the two, one file grew and another came to the folder.
	for name, data := range map[string]string{"a.jpg": "um maior", "novo.jpg": "novo"} {
		if err := os.WriteFile(filepath.Join(paths[0], name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	srv.ID = "t2"
	again, err := app.ResendFiles(failed.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Stage != StageOffered || again.ID != "t2" || again.Code == "" || again.Error != "" || again.Progress != nil ||
		again.Name != "fotos" || !again.Folder || again.Files != 2 || again.Bytes != 12 {
		t.Fatalf("again = %+v, want a fresh offer of the same 2 files", again)
	}
	if list := app.Transfers(); len(list) != 1 {
		t.Errorf("transfers = %+v, want only the new one", list)
	}

	receiver := counterpart(srv, apiclient.TransferReceiver, link)
	claimed, err := receiver.Claim(context.Background(), again.Code)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := receiver.Receive(context.Background(), claimed.ID, dir); err != nil {
		t.Fatal(err)
	}
	waitStage(t, app, again.ID, StageDone)
	for name, want := range map[string]string{"a.jpg": "um maior", "b/c.jpg": "dois", "novo.jpg": ""} {
		if got, _ := os.ReadFile(filepath.Join(dir, "fotos", name)); string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestSendingAgainSaysWhichFileIsGone(t *testing.T) {
	srv := transferflowtest.NewServer()
	app, _, _ := transferApp(t, srv, apiclient.TransferSender, transferflowtest.NewLink(), true)
	paths := dragged(t, map[string]string{"a.jpg": "um", "b/c.jpg": "dois"})
	failed := failedSend(t, app, srv, paths)
	if err := os.Remove(filepath.Join(paths[0], "b", "c.jpg")); err != nil {
		t.Fatal(err)
	}

	if _, err := app.ResendFiles(failed.ID); err == nil || err.Error() != "não encontrei fotos/b/c.jpg neste PC" {
		t.Errorf("resend = %v, want it to name fotos/b/c.jpg", err)
	}
	if list := app.Transfers(); len(list) != 1 || list[0].Stage != StageFailed {
		t.Errorf("transfers = %+v, want the failed one still there", list)
	}
}

// Without it the person would have to pick the files again.
func TestASendThatCouldNotGoAgainStaysToBeTriedAgain(t *testing.T) {
	srv := transferflowtest.NewServer()
	app, _, svc := transferApp(t, srv, apiclient.TransferSender, transferflowtest.NewLink(), true)
	failed := failedSend(t, app, srv, dragged(t, map[string]string{"a.jpg": "um"}))
	_ = svc.conn.Close()
	eventually(t, func() bool { return app.State().Network.State == NetworkNoService })

	for range 2 {
		if _, err := app.ResendFiles(failed.ID); err == nil || err.Error() != errNoService.Error() {
			t.Fatalf("resend = %v, want %v", err, errNoService)
		}
		if list := app.Transfers(); len(list) != 1 || list[0].ID != failed.ID || list[0].Error != failed.Error {
			t.Fatalf("transfers = %+v, want %+v back", list, failed)
		}
	}
}

func TestOnlyAStoppedSendGoesAgain(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, _ := transferApp(t, srv, apiclient.TransferSender, link, true)
	offer, err := app.SendFiles(dragged(t, map[string]string{"a.jpg": "um"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{offer.ID, "nenhuma"} {
		if _, err := app.ResendFiles(id); !errors.Is(err, errNoStoppedSend) {
			t.Errorf("resend of %s = %v, want %v", id, err, errNoStoppedSend)
		}
	}
	if tr := app.transferNamed(offer.ID); tr.Stage != StageOffered {
		t.Errorf("the running send = %+v, want it untouched", tr)
	}
}

// The service may restart, into an update for one, between the code and the answer.
func TestAcceptingWaitsForARoomNetworkThatWentDown(t *testing.T) {
	srv, link := transferflowtest.NewServer(), transferflowtest.NewLink()
	app, _, svc := transferApp(t, srv, apiclient.TransferReceiver, link, false)
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnected}})
	eventually(t, func() bool { return app.State().Network.State == NetworkConnected })
	sender := counterpart(srv, apiclient.TransferSender, link)
	claimed := claimFrom(t, app, sender, dragged(t, map[string]string{"a.jpg": "um"}))
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateStopped}})
	eventually(t, func() bool { return app.State().Network.State == NetworkOff })

	accepted := make(chan error, 1)
	go func() { accepted <- app.AcceptTransfer(claimed.ID) }()
	if req := svc.next(t); req.Op != control.OpRoomsUp {
		t.Fatalf("request = %+v, want the rooms up", req)
	}
	if st := srv.State(); st != apiclient.TransferClaimed {
		t.Fatalf("server state %q before the rooms are up, want claimed", st)
	}
	svc.send(t, control.Event{Rooms: &control.RoomsStatus{State: roomsupervisor.StateConnected}})
	if err := <-accepted; err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return srv.State() == apiclient.TransferAccepted })
}
