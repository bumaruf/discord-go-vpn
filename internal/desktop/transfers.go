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
	// StageStarting: bringing the room interface up and asking the server, before there is an
	// offer. The transfer takes its ID when it leaves this stage.
	StageStarting = "starting"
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
	errRoomsNotUp     = errors.New("a rede das salas não ligou")
	errTransferEnded  = errors.New("essa transferência já acabou")
	errNoStoppedSend  = errors.New("só um envio que parou pode ir de novo")
	errStillSending   = errors.New("um envio por vez: espere este acabar ou cancele")
	errStillReceiving = errors.New("um recebimento por vez: espere este acabar ou cancele")
)

type TransferProgress struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// Transfer is a file transfer as the window draws it. Role is the server's.
type Transfer struct {
	ID        string `json:"id"`
	Role      string `json:"role"`
	Stage     string `json:"stage"`
	Code      string `json:"code,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
	Peer      string `json:"peer,omitempty"`
	// Name is the only file or folder at the top, empty when there are several or while a
	// receiver doesn't know it yet; Folder says it is a folder.
	Name     string            `json:"name,omitempty"`
	Folder   bool              `json:"folder,omitempty"`
	Files    int               `json:"files"`
	Bytes    int64             `json:"bytes"`
	Progress *TransferProgress `json:"progress,omitempty"`
	// Dir is where a receiver saves; Saved, the names the sent files and folders got there.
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
	// startID was the ID before the offer: a click on Cancel may still carry it.
	startID string
	// bundle is what a sender sends, kept to send again; resends, the stopped send this one is
	// of, which takes its place back if this one can't start.
	bundle       transfer.Bundle
	resends      *transferRun
	cancel       context.CancelCauseFunc
	stopWatch    context.CancelFunc
	lastProgress time.Time
}

// Transfers returns the last transfer of each side, unless it was dismissed.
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
		if r.ID == id || r.startID == id {
			return r
		}
	}
	return nil
}

// takeSide starts r on its side, which holds one transfer at a time, over the one that ended
// there. The start counts in flows; the returned context ends with the transfer's cancel.
func (a *App) takeSide(r *transferRun) (context.Context, error) {
	a.mu.Lock()
	if err := a.mayTurnOn(); err != nil {
		a.mu.Unlock()
		return nil, err
	}
	for _, other := range a.transfers {
		if other.Role == r.Role && !other.ended() {
			a.mu.Unlock()
			if r.Role == apiclient.TransferSender {
				return nil, errStillSending
			}
			return nil, errStillReceiving
		}
	}
	a.transfers = slices.DeleteFunc(a.transfers, func(other *transferRun) bool { return other.Role == r.Role })
	r.startID = "starting-" + r.Role
	r.ID, r.Stage = r.startID, StageStarting
	a.transfers = append(a.transfers, r)
	ctx := a.runLocked(r)
	a.mu.Unlock()
	a.publishTransfers()
	return ctx, nil
}

// notStarted ends a start that failed, which the call that asked for it reports, or that the
// person cancelled.
func (a *App) notStarted(ctx context.Context, r *transferRun, err error) (Transfer, error) {
	defer a.flows.Done()
	if errors.Is(context.Cause(ctx), context.Canceled) {
		a.updateTransfer(r, func(r *transferRun) { r.Stage, r.cancel = StageCancelled, nil })
		return a.copyOf(r), nil
	}
	a.mu.Lock()
	if i := slices.Index(a.transfers, r); i >= 0 && r.resends != nil {
		a.transfers[i] = r.resends
	} else if i >= 0 {
		a.transfers = slices.Delete(a.transfers, i, i+1)
	}
	a.mu.Unlock()
	a.publishTransfers()
	return Transfer{}, a.failed(err)
}

func (a *App) copyOf(r *transferRun) Transfer {
	a.mu.Lock()
	defer a.mu.Unlock()
	return r.Transfer
}

func (a *App) forgetTransfer(id string) {
	a.mu.Lock()
	a.transfers = slices.DeleteFunc(a.transfers, func(r *transferRun) bool { return r.ID == id })
	a.mu.Unlock()
	a.publishTransfers()
}

// SendFiles offers the dragged or picked files and folders and sends them to whoever claims the code
// and accepts, reporting with EventTransfers. Cancelled before the offer, it returns the
// transfer as cancelled.
func (a *App) SendFiles(paths []string) (Transfer, error) {
	bundle, err := transfer.Collect(paths)
	if err != nil {
		return Transfer{}, errors.New(errtext.Translate(err))
	}
	return a.sendBundle(bundle, nil)
}

// ResendFiles sends the files of a stopped send again, from the start and with another code,
// as SendFiles does. The stopped one stays if this one can't start.
func (a *App) ResendFiles(id string) (Transfer, error) {
	a.mu.Lock()
	stopped := a.findTransfer(id)
	ok := stopped != nil && stopped.Role == apiclient.TransferSender && stopped.Stage == StageFailed
	a.mu.Unlock()
	if !ok {
		return Transfer{}, errNoStoppedSend
	}
	bundle, err := stopped.bundle.Again()
	if err != nil {
		return Transfer{}, errors.New(errtext.Translate(err))
	}
	return a.sendBundle(bundle, stopped)
}

func (a *App) sendBundle(bundle transfer.Bundle, resends *transferRun) (Transfer, error) {
	content := bundle.Content()
	r := &transferRun{bundle: bundle, resends: resends, Transfer: Transfer{
		Role: apiclient.TransferSender, Name: content.Name, Folder: content.Folder,
		Files: bundle.Files(), Bytes: bundle.Bytes(),
	}}
	ctx, err := a.takeSide(r)
	if err != nil {
		return Transfer{}, err
	}
	flow, err := a.startFlow(ctx)
	if err != nil {
		return a.notStarted(ctx, r, err)
	}
	offer, err := a.askOffer(ctx, func(ctx context.Context) (apiclient.Transfer, error) { return flow.Offer(ctx, bundle) })
	if err != nil {
		return a.notStarted(ctx, r, err)
	}
	a.reportFlow(r, flow)
	a.updateTransfer(r, func(r *transferRun) {
		r.ID, r.Stage, r.Code, r.ExpiresAt = offer.ID, StageOffered, offer.Code, offer.ExpiresAt
		r.resends = nil
	})
	started := a.copyOf(r)
	go func() {
		defer a.flows.Done()
		a.finishTransfer(r, ctx, nil, flow.Send(ctx, offer, bundle))
	}()
	return started, nil
}

// ClaimTransfer spends the code and returns the offer for the person to accept or decline.
// Cancelled before the offer, it returns the transfer as cancelled.
func (a *App) ClaimTransfer(code string) (Transfer, error) {
	r := &transferRun{Transfer: Transfer{Role: apiclient.TransferReceiver}}
	ctx, err := a.takeSide(r)
	if err != nil {
		return Transfer{}, err
	}
	flow, err := a.startFlow(ctx)
	if err != nil {
		return a.notStarted(ctx, r, err)
	}
	offer, err := a.askOffer(ctx, func(ctx context.Context) (apiclient.Transfer, error) {
		return flow.Claim(ctx, strings.TrimSpace(code))
	})
	if err != nil {
		return a.notStarted(ctx, r, err)
	}
	a.mu.Lock()
	if ctx.Err() != nil {
		a.mu.Unlock()
		a.withdraw(offer.ID)
		return a.notStarted(ctx, r, context.Cause(ctx))
	}
	watchCtx, stopWatch := context.WithCancel(a.ctx)
	r.ID, r.Stage, r.Peer = offer.ID, StageClaimed, offer.PeerNickname
	r.Files, r.Bytes = offer.Files, offer.Bytes
	r.cancel, r.stopWatch = nil, stopWatch
	a.mu.Unlock()
	defer a.flows.Done()
	a.publishTransfers()
	claimed := a.copyOf(r)
	go a.watchOffer(watchCtx, r)
	return claimed, nil
}

// askOffer makes the request that opens or claims an offer. Once ctx ends it stops waiting, but
// not the request: the server may already have taken it, so an offer that still comes is
// withdrawn instead of keeping the other side waiting.
func (a *App) askOffer(ctx context.Context, request func(context.Context) (apiclient.Transfer, error)) (apiclient.Transfer, error) {
	type answer struct {
		offer apiclient.Transfer
		err   error
	}
	answered := make(chan answer)
	a.flows.Add(1)
	go func() {
		defer a.flows.Done()
		reqCtx, cancel := a.request()
		defer cancel()
		offer, err := request(reqCtx)
		select {
		case answered <- answer{offer, err}:
		case <-ctx.Done():
			if err == nil {
				a.withdraw(offer.ID)
			}
		}
	}()
	select {
	case got := <-answered:
		return got.offer, got.err
	case <-ctx.Done():
		return apiclient.Transfer{}, context.Cause(ctx)
	}
}

func (a *App) withdraw(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	_ = a.apiFlow().Decline(ctx, id)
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

// AcceptTransfer receives a claimed offer into Downloads/Shade, reporting with EventTransfers. An
// offer whose accept failed here can be accepted again.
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
	// The offer outlives a room network that went down since, and the server's accept doesn't.
	flow, err := a.startFlow(a.ctx)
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
		ctx = a.runLocked(r)
	}
	a.mu.Unlock()
	if !accepted {
		return errTransferEnded
	}
	a.reportFlow(r, flow)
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
	// Under mu, so a claim that is becoming an offer sees it.
	a.mu.Lock()
	defer a.mu.Unlock()
	if r := a.findTransfer(id); r != nil && r.cancel != nil {
		r.cancel(nil)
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
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	a.quitTransfers(ctx)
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

// quitTransfers closes the share link, declines the offer waiting for an answer and cancels what
// is running, which tells the server on its own.
func (a *App) quitTransfers(ctx context.Context) {
	a.CloseShareLink()
	a.mu.Lock()
	var waiting []string
	for _, r := range a.transfers {
		if r.awaitingAccept() {
			waiting = append(waiting, r.ID)
		}
	}
	a.mu.Unlock()
	for _, id := range waiting {
		_ = a.decline(ctx, id)
	}
	a.endTransfers(context.Canceled)
}

// forgetTransfers leaves nothing of an account's transfers to the next one.
func (a *App) forgetTransfers() {
	a.CloseShareLink()
	a.endTransfers(context.Canceled)
	a.mu.Lock()
	for _, r := range a.transfers {
		r.stopWatching()
	}
	a.transfers = nil
	a.mu.Unlock()
	a.publishTransfers()
}

func (a *App) awaitingAccept(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.findTransfer(id)
	return r != nil && r.awaitingAccept()
}

// startFlow brings the room interface up if it is down.
func (a *App) startFlow(ctx context.Context) (*transferflow.Flow, error) {
	if err := a.roomsUp(ctx); err != nil {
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

func (a *App) roomsUp(ctx context.Context) error {
	a.mu.Lock()
	n := a.network
	a.mu.Unlock()
	switch n.State {
	case NetworkOff:
		if err := a.NetworkUp(); err != nil {
			return err
		}
	case NetworkRetrying:
		// The service may be waiting longer than roomsUpTimeout to reconnect.
		a.refreshNetwork()
	}
	ctx, cancel := context.WithTimeout(ctx, roomsUpTimeout)
	defer cancel()
	a.await(ctx, func() bool {
		s := a.network.State
		return s == NetworkConnected || s == NetworkNoService || s == NetworkUnavailable
	})
	a.mu.Lock()
	n = a.network
	a.mu.Unlock()
	switch {
	case n.State == NetworkConnected:
		return nil
	case n.State == NetworkNoService:
		return errNoService
	case n.State == NetworkUnavailable:
		return errors.New(n.Error)
	case n.Error != "":
		return errors.Join(errRoomsNotUp, errors.New(n.Error))
	}
	return errRoomsNotUp
}

// runLocked counts r in flows and returns its context, which CancelTransfer, Stop or a lost
// service end. The caller holds mu, and calls a.flows.Done once r stops running.
func (a *App) runLocked(r *transferRun) context.Context {
	ctx, cancel := context.WithCancelCause(a.ctx)
	r.cancel = cancel
	a.flows.Add(1)
	return ctx
}

// reportFlow makes flow, not running yet, report into r.
func (a *App) reportFlow(r *transferRun, flow *transferflow.Flow) {
	flow.Events = transferflow.Events{
		Claimed: func(t apiclient.Transfer) {
			a.updateTransfer(r, func(r *transferRun) { r.Stage, r.Peer, r.Code = StageClaimed, t.PeerNickname, "" })
		},
		Connecting: func() { a.updateTransfer(r, func(r *transferRun) { r.Stage = StageConnecting }) },
		Connected:  func() { a.updateTransfer(r, func(r *transferRun) { r.Stage = StageMoving }) },
		Content: func(c transfer.Content) {
			a.updateTransfer(r, func(r *transferRun) { r.Name, r.Folder = c.Name, c.Folder })
		},
		Progress: func(p transfer.Progress) { a.reportProgress(r, p) },
	}
}

func (a *App) reportProgress(r *transferRun, p transfer.Progress) {
	a.mu.Lock()
	r.Progress = &TransferProgress{Done: p.Done, Total: p.Total}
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
