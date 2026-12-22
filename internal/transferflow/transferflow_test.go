package transferflow

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transfer"
	"github.com/bumaruf/discord-go-vpn/internal/transferflow/transferflowtest"
)

const (
	senderAddr   = transferflowtest.SenderAddr
	receiverAddr = transferflowtest.ReceiverAddr
)

type sides struct {
	srv              *transferflowtest.Server
	sender, receiver *Flow
	senderPairs      *transferflowtest.Pairs
	receiverPairs    *transferflowtest.Pairs
	link             *transferflowtest.Link
}

func newSides() *sides {
	s := &sides{srv: transferflowtest.NewServer(), senderPairs: &transferflowtest.Pairs{}, receiverPairs: &transferflowtest.Pairs{}}
	l := transferflowtest.NewLink()
	s.link = l
	flow := func(role string, pairs *transferflowtest.Pairs) *Flow {
		return &Flow{
			API: s.srv.API(role), Pairs: pairs,
			EventsRetry: 5 * time.Millisecond, KeepAlive: 10 * time.Millisecond, DirectTimeout: 300 * time.Millisecond,
			Listen: l.Listen, Dial: l.Dial,
		}
	}
	s.sender = flow(apiclient.TransferSender, s.senderPairs)
	s.receiver = flow(apiclient.TransferReceiver, s.receiverPairs)
	return s
}

func bundleOf(t *testing.T, files map[string]string) transfer.Bundle {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pasta")
	for name, data := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := transfer.Collect([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// offer opens the offer and starts Send, returning the code and Send's result channel.
func (s *sides) offer(t *testing.T, ctx context.Context, b transfer.Bundle) (code string, result chan error) {
	t.Helper()
	offer, err := s.sender.Offer(ctx, b)
	if err != nil {
		t.Fatalf("Offer: %v", err)
	}
	result = make(chan error, 1)
	go func() { result <- s.sender.Send(ctx, offer, b) }()
	return offer.Code, result
}

func wait(t *testing.T, result chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("Send never returned")
		return nil
	}
}

func TestSendAndReceive(t *testing.T) {
	s := newSides()
	ctx := context.Background()
	var claimedBy string
	s.sender.Events.Claimed = func(tr apiclient.Transfer) { claimedBy = tr.PeerNickname }
	code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um", "sub/b.txt": "dois"}))

	offer, err := s.receiver.Claim(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	if offer.Files != 2 || offer.Bytes != int64(len("um")+len("dois")) {
		t.Fatalf("offer = %+v", offer)
	}
	dir := t.TempDir()
	saved, err := s.receiver.Receive(ctx, offer.ID, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := wait(t, result); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if len(saved) != 1 || saved[0] != filepath.Join(dir, "pasta") {
		t.Fatalf("saved %q, want the folder", saved)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "pasta", "sub", "b.txt")); string(got) != "dois" {
		t.Errorf("sub/b.txt = %q", got)
	}
	if claimedBy != "bia" {
		t.Errorf("Claimed told %q, want the receiver's nickname", claimedBy)
	}
	if st := s.srv.State(); st != apiclient.TransferDone {
		t.Errorf("server state %q, want done", st)
	}
	if n := s.senderPairs.Count() + s.receiverPairs.Count(); n != 0 {
		t.Errorf("%d pairs left on the room interfaces", n)
	}
	pair := pairOfTest(t, s)
	if pair.Endpoints[0] != "198.51.100.1:51820" || pair.PublicKey != "key" {
		t.Errorf("pair %+v", pair)
	}
}

func pairOfTest(t *testing.T, s *sides) roomsupervisor.Pair {
	t.Helper()
	tr, _ := s.srv.API(apiclient.TransferReceiver).Transfer(context.Background(), "t1")
	tr.Pairing = &apiclient.Pairing{PubKey: "key", Endpoint: "198.51.100.1:51820", Secret: "x", Address: receiverAddr, PeerAddress: senderAddr}
	p, err := pairOf(tr)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNoDirectPathFailsBothSidesWithNothingSaved(t *testing.T) {
	s := newSides()
	s.senderPairs.Blocked, s.receiverPairs.Blocked = true, true
	ctx := context.Background()
	code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	offer, err := s.receiver.Claim(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	started := time.Now()
	if _, err := s.receiver.Receive(ctx, offer.ID, dir); !errors.Is(err, ErrNoDirectPath) {
		t.Fatalf("Receive = %v, want ErrNoDirectPath", err)
	}
	if took := time.Since(started); took > 2*time.Second {
		t.Errorf("Receive took %v to give up", took)
	}
	if err := wait(t, result); !errors.Is(err, ErrNoDirectPath) && !errors.Is(err, transfer.ErrPeerGone) {
		t.Fatalf("Send = %v, want no direct path", err)
	}
	if st := s.srv.State(); st != apiclient.TransferFailed {
		t.Errorf("server state %q, want failed", st)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("saved %d entries", len(entries))
	}
	if n := s.senderPairs.Count() + s.receiverPairs.Count(); n != 0 {
		t.Errorf("%d pairs left on the room interfaces", n)
	}
}

func TestDeclinedOfferEndsTheSender(t *testing.T) {
	s := newSides()
	ctx := context.Background()
	code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	offer, err := s.receiver.Claim(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.receiver.Decline(ctx, offer.ID); err != nil {
		t.Fatal(err)
	}
	if err := wait(t, result); !errors.Is(err, ErrDeclined) {
		t.Fatalf("Send = %v, want ErrDeclined", err)
	}
	if st := s.srv.State(); st != apiclient.TransferCancelled {
		t.Errorf("server state %q, want cancelled", st)
	}
}

func TestAnOfferEndedOnTheServerSaysWhy(t *testing.T) {
	for state, want := range map[string]error{
		apiclient.TransferExpired: ErrExpired,
		apiclient.TransferVoided:  ErrVoided,
		apiclient.TransferFailed:  transfer.ErrPeerGone,
	} {
		s := newSides()
		_, result := s.offer(t, context.Background(), bundleOf(t, map[string]string{"a.txt": "um"}))
		s.srv.SetState(state)
		if err := wait(t, result); !errors.Is(err, want) {
			t.Errorf("%s: Send = %v, want %v", state, err, want)
		}
	}
}

func TestCancellingTheSenderCancelsOnTheServer(t *testing.T) {
	s := newSides()
	ctx, cancel := context.WithCancel(context.Background())
	_, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	cancel()
	if err := wait(t, result); !errors.Is(err, context.Canceled) {
		t.Fatalf("Send = %v, want context.Canceled", err)
	}
	if st := s.srv.State(); st != apiclient.TransferCancelled {
		t.Errorf("server state %q, want cancelled", st)
	}
}

// The sender reads the transfer when the server's event stream says it changed, not on a timer.
func TestTheSenderHearsOfTheClaimFromTheEventStream(t *testing.T) {
	s := newSides()
	ctx := context.Background()
	claimed := make(chan string, 1)
	s.sender.Events.Claimed = func(tr apiclient.Transfer) { claimed <- tr.PeerNickname }
	code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	for s.srv.Streams() == 0 {
		time.Sleep(time.Millisecond)
	}

	s.srv.Mute()
	if _, err := s.receiver.Claim(ctx, code); err != nil {
		t.Fatal(err)
	}
	select {
	case peer := <-claimed:
		t.Fatalf("the sender heard %q claim with no event", peer)
	case <-time.After(100 * time.Millisecond):
	}
	s.srv.Unmute()
	select {
	case peer := <-claimed:
		if peer != "bia" {
			t.Errorf("Claimed told %q", peer)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the event never reached the sender")
	}
	if err := s.receiver.Decline(ctx, "t1"); err != nil {
		t.Fatal(err)
	}
	if err := wait(t, result); !errors.Is(err, ErrDeclined) {
		t.Fatalf("Send = %v, want ErrDeclined", err)
	}
}

// A change made while the stream was down shows up once it opens again.
func TestTheSenderReadsTheTransferAgainWhenTheStreamReopens(t *testing.T) {
	s := newSides()
	ctx := context.Background()
	claimed := make(chan struct{}, 1)
	s.sender.Events.Claimed = func(apiclient.Transfer) { claimed <- struct{}{} }
	code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))

	s.srv.Drop()
	if _, err := s.receiver.Claim(ctx, code); err != nil {
		t.Fatal(err)
	}
	s.srv.Resume()
	select {
	case <-claimed:
	case err := <-result:
		t.Fatalf("Send ended with %v when the stream dropped", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the claim made while the stream was down never reached the sender")
	}
	s.srv.SetState(apiclient.TransferExpired)
	if err := wait(t, result); !errors.Is(err, ErrExpired) {
		t.Fatalf("Send = %v, want ErrExpired", err)
	}
}

// A stream that keeps failing still lets the sender see the transfer end.
func TestTheSenderReadsTheTransferWhileTheStreamIsDown(t *testing.T) {
	s := newSides()
	_, result := s.offer(t, context.Background(), bundleOf(t, map[string]string{"a.txt": "um"}))
	s.srv.Drop()
	s.srv.SetState(apiclient.TransferExpired)
	if err := wait(t, result); !errors.Is(err, ErrExpired) {
		t.Fatalf("Send = %v, want ErrExpired", err)
	}
}

// While the person decides, the receiver hears from the event stream that the offer ended.
func TestTheReceiverHearsTheOfferEndWhileDeciding(t *testing.T) {
	for name, tc := range map[string]struct {
		end  func(s *sides)
		want error
	}{
		"sender cancelled": {func(s *sides) {
			_, _ = s.srv.API(apiclient.TransferSender).CloseTransfer(context.Background(), "t1", apiclient.TransferCancelled)
		}, ErrOfferCancelled},
		"expired": {func(s *sides) { s.srv.SetState(apiclient.TransferExpired) }, ErrOfferExpired},
	} {
		s := newSides()
		ctx := context.Background()
		b := bundleOf(t, map[string]string{"a.txt": "um"})
		offer, err := s.sender.Offer(ctx, b)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.receiver.Claim(ctx, offer.Code); err != nil {
			t.Fatal(err)
		}
		watched := make(chan error, 1)
		go func() { watched <- s.receiver.WatchOffer(ctx, offer.ID) }()
		for s.srv.Streams() == 0 {
			time.Sleep(time.Millisecond)
		}
		tc.end(s)
		if err := wait(t, watched); !errors.Is(err, tc.want) {
			t.Errorf("%s: WatchOffer = %v, want %v", name, err, tc.want)
		}
	}
}

// Accepting ends the watch without an error, and so does the person's own cancel.
func TestWatchingAnOfferEndsQuietlyOnceAccepted(t *testing.T) {
	s := newSides()
	ctx := context.Background()
	offer, err := s.sender.Offer(ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.receiver.Claim(ctx, offer.Code); err != nil {
		t.Fatal(err)
	}
	watched := make(chan error, 1)
	go func() { watched <- s.receiver.WatchOffer(ctx, offer.ID) }()
	if _, err := s.srv.API(apiclient.TransferReceiver).AcceptTransfer(ctx, offer.ID); err != nil {
		t.Fatal(err)
	}
	if err := wait(t, watched); err != nil {
		t.Errorf("WatchOffer after the accept = %v", err)
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.receiver.WatchOffer(cancelled, offer.ID); !errors.Is(err, context.Canceled) {
		t.Errorf("WatchOffer on a cancelled ctx = %v", err)
	}
}

// Mid-transfer, the other side cancelling stops this one at once. Its failing does not: it
// stops sending, and this side's own stall says what happened (as when the path is cut).
func TestOnlyTheOtherSidesCancelStopsATransferUnderWay(t *testing.T) {
	for state, want := range map[string]error{
		apiclient.TransferCancelled: transfer.ErrPeerGone,
		apiclient.TransferFailed:    nil,
	} {
		s := newSides()
		ctx := context.Background()
		code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
		offer, err := s.receiver.Claim(ctx, code)
		if err != nil {
			t.Fatal(err)
		}
		once := false
		s.receiver.Events.Progress = func(transfer.Progress) {
			if once {
				return
			}
			once = true
			// The server hears the other side end while this side is mid-file, then the
			// watch, which reads every KeepAlive, gets its turn.
			s.srv.SetState(state)
			time.Sleep(10 * s.receiver.KeepAlive)
		}
		if _, err := s.receiver.Receive(ctx, offer.ID, t.TempDir()); !errors.Is(err, want) {
			t.Errorf("the other side %s: Receive = %v, want %v", state, err, want)
		}
		_ = wait(t, result)
	}
}

// The direct path goes away with the side that cancelled, so only the server can tell the other
// one: its events do, long before the next KeepAlive.
func TestACancelReachesTheOtherSideWithoutWaitingForTheKeepAlive(t *testing.T) {
	s := newSides()
	s.receiver.KeepAlive = time.Hour
	ctx := context.Background()
	code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	offer, err := s.receiver.Claim(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	once := false
	s.receiver.Events.Progress = func(transfer.Progress) {
		if !once {
			once = true
			s.srv.SetState(apiclient.TransferCancelled)
			time.Sleep(200 * time.Millisecond)
		}
	}
	if _, err := s.receiver.Receive(ctx, offer.ID, t.TempDir()); !errors.Is(err, transfer.ErrPeerGone) {
		t.Errorf("Receive = %v, want ErrPeerGone", err)
	}
	_ = wait(t, result)
}

// A receiver that fails before it reaches the sender ends the sender, which would otherwise
// wait for it forever.
func TestTheReceiverFailingBeforeItConnectsEndsTheSender(t *testing.T) {
	s := newSides()
	ctx := context.Background()
	code, result := s.offer(t, ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	receiver := s.srv.API(apiclient.TransferReceiver)
	claimed, err := receiver.ClaimTransfer(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := receiver.AcceptTransfer(ctx, claimed.ID); err != nil {
		t.Fatal(err)
	}
	for !s.link.Listening() {
		time.Sleep(time.Millisecond)
	}
	if _, err := receiver.CloseTransfer(ctx, claimed.ID, apiclient.TransferFailed); err != nil {
		t.Fatal(err)
	}
	if err := wait(t, result); !errors.Is(err, transfer.ErrPeerGone) {
		t.Fatalf("Send = %v, want ErrPeerGone", err)
	}
}

// A read that fails on a network blip is tried again rather than ending the wait.
func TestAWaitOutlastsAFailedRead(t *testing.T) {
	s := newSides()
	ctx := context.Background()
	offer, err := s.sender.Offer(ctx, bundleOf(t, map[string]string{"a.txt": "um"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.receiver.Claim(ctx, offer.Code); err != nil {
		t.Fatal(err)
	}
	watched := make(chan error, 1)
	go func() { watched <- s.receiver.WatchOffer(ctx, offer.ID) }()
	for s.srv.Streams() == 0 {
		time.Sleep(time.Millisecond)
	}
	s.srv.FailReads(2)
	if _, err := s.srv.API(apiclient.TransferSender).CloseTransfer(ctx, offer.ID, apiclient.TransferCancelled); err != nil {
		t.Fatal(err)
	}
	if err := wait(t, watched); !errors.Is(err, ErrOfferCancelled) {
		t.Fatalf("WatchOffer = %v, want ErrOfferCancelled", err)
	}
}

func TestPairOfRefusesWhatIsNotAPair(t *testing.T) {
	for name, p := range map[string]*apiclient.Pairing{
		"none":         nil,
		"no key":       {Secret: "s", Address: senderAddr, PeerAddress: receiverAddr},
		"no secret":    {PubKey: "k", Address: senderAddr, PeerAddress: receiverAddr},
		"room address": {PubKey: "k", Secret: "s", Address: "10.20.1.2", PeerAddress: receiverAddr},
		"same address": {PubKey: "k", Secret: "s", Address: senderAddr, PeerAddress: senderAddr},
		"garbage":      {PubKey: "k", Secret: "s", Address: "x", PeerAddress: receiverAddr},
	} {
		if _, err := pairOf(apiclient.Transfer{ID: "t1", Pairing: p}); !errors.Is(err, ErrNoPairing) {
			t.Errorf("%s: pairOf = %v, want ErrNoPairing", name, err)
		}
	}
}

func TestServicePairsWaitsForTheServiceToReachThePairDirectly(t *testing.T) {
	var sent []control.Request
	p := NewServicePairs(func(r control.Request) error { sent = append(sent, r); return nil })
	pair := roomsupervisor.Pair{ID: "t1", PublicKey: "k", Address: netip.MustParseAddr(senderAddr), PeerAddress: netip.MustParseAddr(receiverAddr)}
	if err := p.Set(pair); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- p.WaitDirect(context.Background(), "t1") }()
	p.Update(control.RoomsStatus{DirectPairs: []string{"other"}})
	select {
	case err := <-done:
		t.Fatalf("WaitDirect returned %v before the pair was direct", err)
	case <-time.After(50 * time.Millisecond):
	}
	p.Update(control.RoomsStatus{DirectPairs: []string{"other", "t1"}})
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.WaitDirect(ctx, "t2"); !errors.Is(err, context.Canceled) {
		t.Errorf("WaitDirect on a cancelled ctx = %v", err)
	}
	p.Remove("t1")
	if len(sent) != 2 || sent[0].Op != control.OpPairSet || sent[0].Pair.ID != "t1" ||
		sent[1].Op != control.OpPairRemove || sent[1].PairID != "t1" {
		t.Errorf("sent %+v", sent)
	}
}

func TestSaveDirIsDownloadsShade(t *testing.T) {
	if got, want := SaveDir("/home/ana"), filepath.Join("/home/ana", "Downloads", "Shade"); got != want {
		t.Errorf("SaveDir = %q, want %q", got, want)
	}
}
