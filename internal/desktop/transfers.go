package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/transfer"
	"github.com/bumaruf/discord-go-vpn/internal/transferflow"
)

// Transfer stages the window draws.
const (
	// StageOffered: the sender's code is out.
	StageOffered = "offered"
	// StageClaimed: someone typed the code; the receiver's offer waits to be accepted or declined.
	StageClaimed    = "claimed"
	StageConnecting = "connecting"
	StageMoving     = "moving"
	StageDone       = "done"
	StageFailed     = "failed"
	StageCancelled  = "cancelled"
)

const (
	roomsUpTimeout = 30 * time.Second
	// progressEvery keeps the progress from flooding the window.
	progressEvery = 200 * time.Millisecond
	// stopTimeout bounds how long closing the app waits for the server to hear the transfers end.
	stopTimeout = 5 * time.Second
)

var (
	errRoomsOff      = errors.New("a rede das salas está desligada neste PC, e a transferência passa por ela")
	errRoomsNotUp    = errors.New("a rede das salas não ligou")
	errTransferEnded = errors.New("essa transferência já acabou")
)

type TransferProgress struct {
	Path  string `json:"path"`
	File  int    `json:"file"`
	Files int    `json:"files"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// Transfer is a file transfer as the window draws it. Role is the server's.
type Transfer struct {
	ID        string            `json:"id"`
	Role      string            `json:"role"`
	Stage     string            `json:"stage"`
	Code      string            `json:"code,omitempty"`
	ExpiresAt string            `json:"expires_at,omitempty"`
	Peer      string            `json:"peer,omitempty"`
	Files     int               `json:"files"`
	Bytes     int64             `json:"bytes"`
	Progress  *TransferProgress `json:"progress,omitempty"`
	// Dir is where a receiver saves; Saved, the names the dragged files and folders got there.
	Dir   string   `json:"dir,omitempty"`
	Saved []string `json:"saved,omitempty"`
	Error string   `json:"error,omitempty"`
}

func (t Transfer) ended() bool {
	return t.Stage == StageDone || t.Stage == StageFailed || t.Stage == StageCancelled
}

func (t Transfer) awaitingAccept() bool {
	return t.Role == apiclient.TransferReceiver && t.Stage == StageClaimed
}

// transferRun is a transfer this app holds; cancel is set while its flow runs, and stopWatch while a
// claimed offer waits for the person.
type transferRun struct {
	Transfer
	cancel       context.CancelCauseFunc
	stopWatch    context.CancelFunc
	lastProgress time.Time
}

// Transfers returns the transfers since the app opened, oldest first.
func (a *App) Transfers() []Transfer {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.transferList()
}

// transferList copies the transfers. Callers hold mu.
func (a *App) transferList() []Transfer {
	out := make([]Transfer, len(a.transfers))
	for i, r := range a.transfers {
		out[i] = r.Transfer
		out[i].Saved = slices.Clone(r.Saved)
		if r.Progress != nil {
			p := *r.Progress
			out[i].Progress = &p
		}
	}
	return out
}

func (a *App) publishTransfers() {
	a.mu.Lock()
	list := a.transferList()
	a.mu.Unlock()
	a.emit.Emit(EventTransfers, list)
}

func (a *App) updateTransfer(r *transferRun, change func(*transferRun)) {
	a.mu.Lock()
	change(r)
	a.mu.Unlock()
	a.publishTransfers()
}

// findTransfer returns the transfer by id. Callers hold mu.
func (a *App) findTransfer(id string) *transferRun {
	for _, r := range a.transfers {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (a *App) addTransfer(r *transferRun) {
	a.mu.Lock()
	a.transfers = append(a.transfers, r)
	a.mu.Unlock()
	a.publishTransfers()
}

func (a *App) forgetTransfer(id string) {
	a.mu.Lock()
	a.transfers = slices.DeleteFunc(a.transfers, func(r *transferRun) bool { return r.ID == id })
	a.mu.Unlock()
	a.publishTransfers()
}

// SendFiles offers the dragged files and folders and sends them to whoever claims the code
// and accepts, reporting with EventTransfers. With the room interface off it fails with
// errRoomsOff, unless turnOnRooms says the person agreed to turn it on.
func (a *App) SendFiles(paths []string, turnOnRooms bool) (Transfer, error) {
	bundle, err := transfer.Collect(paths)
	if err != nil {
		return Transfer{}, errors.New(errtext.Translate(err))
	}
	flow, err := a.startFlow(turnOnRooms)
	if err != nil {
		return Transfer{}, err
	}
	reqCtx, cancelReq := a.request()
	offer, err := flow.Offer(reqCtx, bundle)
	cancelReq()
	if err != nil {
		return Transfer{}, a.failed(err)
	}
	r := &transferRun{Transfer: Transfer{
		ID: offer.ID, Role: apiclient.TransferSender, Stage: StageOffered, Code: offer.Code,
		ExpiresAt: offer.ExpiresAt, Files: offer.Files, Bytes: offer.Bytes,
	}}
	ctx := a.startTransfer(r, flow)
	a.addTransfer(r)
	go func() {
		defer a.flows.Done()
		a.finishTransfer(r, ctx, nil, flow.Send(ctx, offer, bundle))
	}()
	return r.Transfer, nil
}

// ClaimTransfer spends the code and returns the offer for the person to accept or decline.
// The room interface is needed as for SendFiles.
func (a *App) ClaimTransfer(code string, turnOnRooms bool) (Transfer, error) {
	flow, err := a.startFlow(turnOnRooms)
	if err != nil {
		return Transfer{}, err
	}
	reqCtx, cancelReq := a.request()
	offer, err := flow.Claim(reqCtx, strings.TrimSpace(code))
	cancelReq()
	if err != nil {
		return Transfer{}, a.failed(err)
	}
	watchCtx, stopWatch := context.WithCancel(a.ctx)
	r := &transferRun{Transfer: Transfer{
		ID: offer.ID, Role: apiclient.TransferReceiver, Stage: StageClaimed, Peer: offer.PeerNickname,
		Files: offer.Files, Bytes: offer.Bytes,
	}, stopWatch: stopWatch}
	a.addTransfer(r)
	go a.watchOffer(watchCtx, r)
	return r.Transfer, nil
}

// watchOffer fails r's card as soon as the server ends the offer while the person decides.
func (a *App) watchOffer(ctx context.Context, r *transferRun) {
	err := a.apiFlow().WatchOffer(ctx, r.ID)
	if err == nil || ctx.Err() != nil {
		return
	}
	text := a.failed(err).Error()
	a.mu.Lock()
	ended := r.awaitingAccept()
	if ended {
		r.Stage, r.Error, r.stopWatch = StageFailed, text, nil
	}
	a.mu.Unlock()
	if ended {
		a.publishTransfers()
	}
}

// AcceptTransfer receives a claimed offer into Downloads/Shade, reporting with EventTransfers.
func (a *App) AcceptTransfer(id string) error {
	if !a.awaitingAccept(id) {
		return errTransferEnded
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New(errtext.Translate(err))
	}
	dir := transferflow.SaveDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.New(errtext.Translate(err))
	}
	flow, err := a.newFlow()
	if err != nil {
		return err
	}
	// Checked again with the stage change, so a second click doesn't receive twice.
	a.mu.Lock()
	r := a.findTransfer(id)
	accepted := r != nil && r.awaitingAccept()
	var ctx context.Context
	if accepted {
		r.Stage, r.Dir = StageConnecting, dir
		r.stopWatching()
		ctx = a.startTransferLocked(r, flow)
	}
	a.mu.Unlock()
	if !accepted {
		return errTransferEnded
	}
	a.publishTransfers()
	go func() {
		defer a.flows.Done()
		saved, err := flow.Receive(ctx, id, dir)
		a.finishTransfer(r, ctx, saved, err)
	}()
	return nil
}

// DeclineTransfer turns down a claimed offer and forgets it.
func (a *App) DeclineTransfer(id string) error {
	if !a.awaitingAccept(id) {
		return errTransferEnded
	}
	reqCtx, cancel := a.request()
	defer cancel()
	if err := a.decline(reqCtx, id); err != nil {
		return a.failed(err)
	}
	a.forgetTransfer(id)
	return nil
}

func (a *App) decline(ctx context.Context, id string) error {
	a.mu.Lock()
	if r := a.findTransfer(id); r != nil {
		r.stopWatching()
	}
	a.mu.Unlock()
	return a.apiFlow().Decline(ctx, id)
}

// apiFlow is a flow for what needs only the server, apart from the service.
func (a *App) apiFlow() *transferflow.Flow {
	a.mu.Lock()
	defer a.mu.Unlock()
	flow := a.flow
	if flow.API == nil {
		flow.API = a.session.Client()
	}
	return &flow
}

// stopWatching ends the watch of a claimed offer. Callers hold mu.
func (r *transferRun) stopWatching() {
	if r.stopWatch != nil {
		r.stopWatch()
		r.stopWatch = nil
	}
}

// CancelTransfer stops a transfer from either side; an offer not accepted yet is declined.
func (a *App) CancelTransfer(id string) error {
	if a.awaitingAccept(id) {
		return a.DeclineTransfer(id)
	}
	a.mu.Lock()
	var cancel context.CancelCauseFunc
	if r := a.findTransfer(id); r != nil {
		cancel = r.cancel
	}
	a.mu.Unlock()
	if cancel != nil {
		cancel(nil)
	}
	return nil
}

func (a *App) DismissTransfer(id string) {
	a.mu.Lock()
	r := a.findTransfer(id)
	ended := r != nil && r.ended()
	a.mu.Unlock()
	if ended {
		a.forgetTransfer(id)
	}
}

// Stop ends every transfer as the app closes, so the server tells the other side now rather
// than when the code expires.
func (a *App) Stop() {
	a.mu.Lock()
	var waiting []string
	for _, r := range a.transfers {
		if r.awaitingAccept() {
			waiting = append(waiting, r.ID)
		}
	}
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	for _, id := range waiting {
		_ = a.decline(ctx, id)
	}
	a.endTransfers(context.Canceled)
	done := make(chan struct{})
	go func() {
		a.flows.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (a *App) awaitingAccept(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.findTransfer(id)
	return r != nil && r.awaitingAccept()
}

// startFlow makes sure the room interface is up, turning it on only when the person agreed.
func (a *App) startFlow(turnOnRooms bool) (*transferflow.Flow, error) {
	if err := a.roomsUp(turnOnRooms); err != nil {
		return nil, err
	}
	return a.newFlow()
}

func (a *App) newFlow() (*transferflow.Flow, error) {
	flow := a.apiFlow()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pairs == nil {
		return nil, errNoService
	}
	flow.Pairs = a.pairs
	return flow, nil
}

func (a *App) roomsUp(turnOn bool) error {
	a.mu.Lock()
	n := a.network
	a.mu.Unlock()
	switch n.State {
	case NetworkConnected:
		return nil
	case NetworkNoService:
		return errNoService
	case NetworkUnavailable:
		return errors.New(n.Error)
	case NetworkOff:
		if !turnOn {
			return errRoomsOff
		}
		if err := a.NetworkUp(); err != nil {
			return err
		}
	case NetworkRetrying:
		// The service may be waiting longer than roomsUpTimeout to reconnect.
		a.refreshNetwork()
	}
	ctx, cancel := context.WithTimeout(a.ctx, roomsUpTimeout)
	defer cancel()
	if a.await(ctx, func() bool { return a.network.State == NetworkConnected }) {
		return nil
	}
	a.mu.Lock()
	why := a.network.Error
	a.mu.Unlock()
	if why != "" {
		return errors.Join(errRoomsNotUp, errors.New(why))
	}
	return errRoomsNotUp
}

// startTransfer readies r's flow to run: it reports into r and counts in flows, and
// CancelTransfer, Stop or a lost service stop it. Its goroutine calls a.flows.Done.
func (a *App) startTransfer(r *transferRun, flow *transferflow.Flow) context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.startTransferLocked(r, flow)
}

// startTransferLocked is startTransfer for callers that hold mu.
func (a *App) startTransferLocked(r *transferRun, flow *transferflow.Flow) context.Context {
	ctx, cancel := context.WithCancelCause(a.ctx)
	r.cancel = cancel
	a.flows.Add(1)
	flow.Events = transferflow.Events{
		Claimed: func(t apiclient.Transfer) {
			a.updateTransfer(r, func(r *transferRun) { r.Stage, r.Peer, r.Code = StageClaimed, t.PeerNickname, "" })
		},
		Connecting: func() { a.updateTransfer(r, func(r *transferRun) { r.Stage = StageConnecting }) },
		Connected:  func() { a.updateTransfer(r, func(r *transferRun) { r.Stage = StageMoving }) },
		Progress:   func(p transfer.Progress) { a.reportProgress(r, p) },
	}
	return ctx
}

func (a *App) reportProgress(r *transferRun, p transfer.Progress) {
	a.mu.Lock()
	r.Progress = &TransferProgress{Path: p.Path, File: p.File, Files: p.Files, Done: p.Done, Total: p.Total}
	now := time.Now()
	due := p.Done == p.Total || now.Sub(r.lastProgress) >= progressEvery
	if due {
		r.lastProgress = now
	}
	a.mu.Unlock()
	if due {
		a.publishTransfers()
	}
}

func (a *App) finishTransfer(r *transferRun, ctx context.Context, saved []string, err error) {
	if cause := context.Cause(ctx); errors.Is(err, context.Canceled) && cause != nil && !errors.Is(cause, context.Canceled) {
		err = cause
	}
	var text string
	if err != nil && !errors.Is(err, context.Canceled) {
		text = a.failed(err).Error()
	}
	a.updateTransfer(r, func(r *transferRun) {
		r.cancel = nil
		switch {
		case err == nil:
			r.Stage = StageDone
			for _, path := range saved {
				r.Saved = append(r.Saved, filepath.Base(path))
			}
		case errors.Is(err, context.Canceled):
			r.Stage = StageCancelled
		default:
			r.Stage, r.Error = StageFailed, text
		}
	})
}

// endTransfers stops every running transfer, with why.
func (a *App) endTransfers(cause error) {
	a.mu.Lock()
	var cancels []context.CancelCauseFunc
	for _, r := range a.transfers {
		if r.cancel != nil {
			cancels = append(cancels, r.cancel)
		}
	}
	a.mu.Unlock()
	for _, cancel := range cancels {
		cancel(cause)
	}
}
