// Package errorreport tells the owner, through Sentry, that something critical failed. A report
// carries a code, a step and the technical cause, never an error's text: that may hold an address,
// an email or a file's name. What isn't a field of event can't leave.
package errorreport

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

// Code names a critical error. Sentry groups by it, so it never changes once released.
type Code string

const (
	Crash Code = "crash"
	// Panic is one the process survived, as in an HTTP route.
	Panic Code = "panic"

	TunnelGaveUp     Code = "tunnel_gave_up"
	DiscordNotOpened Code = "discord_not_opened"
	UpdateFailing    Code = "update_failing"
	RoomsDown        Code = "rooms_down"

	ServerStart    Code = "server_start"
	WireGuardRead  Code = "wireguard_read"
	LoginEmail     Code = "login_email"
	DatabaseWrites Code = "database_writes"
)

// Choice is what the person decided about error reports on this device.
type Choice string

const (
	// NotTold keeps the reports on the device until the person was told about them.
	NotTold Choice = "not_told"
	On      Choice = "on"
	// Off also deletes the reports still waiting.
	Off Choice = "off"
)

const (
	repeatAfter = 24 * time.Hour
	maxWaiting  = 20
	retryEvery  = time.Hour
	sendTimeout = 10 * time.Second
)

const (
	waitingSuffix = ".json"
	sentFile      = "sent"
	accountFile   = "account"
)

type Options struct {
	// DSN is the Sentry project's address. It only lets one send.
	DSN         string
	Release     string
	Environment string
	// Process tells apart the programs that report to one project.
	Process string
	// Dir keeps the reports until they are sent.
	Dir string
	// Choice is asked at every step; nil is On.
	Choice func() Choice
	// Online is an address of the owner's other than Sentry and the VPS, which tells
	// ReportOnline whether there is internet; empty takes it for granted.
	Online string
	Client *http.Client
	Now    func() time.Time
}

// Reporter reports from one process. A nil one does nothing, which is what a build without a
// DSN gets.
type Reporter struct {
	opts Options
	to   endpoint
	wake chan struct{}

	asking  atomic.Bool // ReportOnline is asking Online
	sending sync.Mutex  // one Flush at a time; taken before mu
	mu      sync.Mutex  // the folder, account and notBefore
	account string
	// notBefore is when Sentry takes reports again.
	notBefore time.Time
}

// New returns nil when there is nowhere to report, or for a development build.
func New(opts Options) *Reporter {
	to, ok := parseDSN(opts.DSN)
	if !ok || opts.Release == "" || opts.Release == "dev" {
		return nil
	}
	if opts.Choice == nil {
		opts.Choice = func() Choice { return On }
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: sendTimeout}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	r := &Reporter{opts: opts, to: to, wake: make(chan struct{}, 1)}
	r.account = r.savedAccount()
	return r
}

// SetAccount names, by its id, the account the next reports come from. It outlives the process,
// for a crash to carry it.
func (r *Reporter) SetAccount(id string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if id == r.account {
		return
	}
	r.account = id
	if id == "" {
		_ = os.Remove(r.path(accountFile))
		return
	}
	_ = r.write(accountFile, []byte(id))
}

func (r *Reporter) savedAccount() string {
	data, _ := os.ReadFile(r.path(accountFile))
	return string(data)
}

// Report queues a critical error, at most once a day for the same code, step and cause. It never
// waits for the network.
func (r *Reporter) Report(code Code, step string, err error) {
	r.queue(failure{code: code, step: step, cause: Cause(err)})
}

// ReportOnline is Report for a failure that being without internet also causes, which is no defect:
// it is dropped unless Online answers now.
func (r *Reporter) ReportOnline(code Code, step string, err error) {
	if r == nil {
		return
	}
	f := failure{code: code, step: step, cause: Cause(err)}
	if r.opts.Choice() == Off || r.repeated(f) || !r.asking.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer r.asking.Store(false)
		if r.online() {
			r.queue(f)
		}
	}()
}

func (r *Reporter) online() bool {
	if r.opts.Online == "" {
		return true
	}
	res, err := r.opts.Client.Head(r.opts.Online)
	if err != nil {
		return false
	}
	_ = res.Body.Close()
	return true
}

// Panic queues what recover returned, with the stack of the call that deferred it.
func (r *Reporter) Panic(step string, value any) {
	if r == nil || value == nil {
		return
	}
	r.queue(failure{code: Panic, step: step, cause: panicCause(value), frames: currentStack()})
}

// failure is one critical error, before it becomes an event.
type failure struct {
	code        Code
	step, cause string
	frames      []frame // newest first
	fatal       bool
	release     string // the one that failed; empty is this one
}

func (f failure) fingerprint() []string {
	print := []string{string(f.code), f.step, f.cause}
	if len(f.frames) > 0 {
		print = append(print, f.frames[0].Function)
	}
	return print
}

func (f failure) key() string { return strings.Join(f.fingerprint(), "|") }

// within says the day since at isn't over. A clock set back counts as over, or the error would
// stay silent until it catches up.
func within(at, now time.Time) bool {
	gone := now.Sub(at)
	return gone >= 0 && gone < repeatAfter
}

func (r *Reporter) repeated(f failure) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return within(r.sent()[f.key()], r.opts.Now())
}

func (r *Reporter) queue(f failure) {
	if r == nil || r.opts.Choice() == Off {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.opts.Now()
	sent := r.sent()
	key := f.key()
	if within(sent[key], now) {
		return
	}
	if len(r.waiting()) >= maxWaiting {
		return
	}
	id := eventID()
	data, err := json.Marshal(r.event(id, now, f))
	if err != nil || r.write(now.UTC().Format("20060102T150405.000000000")+"-"+id+waitingSuffix, data) != nil {
		return
	}
	for k, at := range sent {
		if now.Sub(at) >= repeatAfter {
			delete(sent, k)
		}
	}
	sent[key] = now
	if ledger, err := json.Marshal(sent); err == nil {
		_ = r.write(sentFile, ledger)
	}
	r.poke()
}

func (r *Reporter) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Run sends what waits, and what comes later, until ctx ends.
func (r *Reporter) Run(ctx context.Context) {
	if r == nil {
		return
	}
	retry := time.NewTicker(retryEvery)
	defer retry.Stop()
	for {
		r.Flush(ctx)
		select {
		case <-ctx.Done():
			return
		case <-r.wake:
		case <-retry.C:
		}
	}
}

// ChoiceChanged has Run act on the person's new choice now.
func (r *Reporter) ChoiceChanged() {
	if r != nil {
		r.poke()
	}
}

// Flush tries once to send what waits. What Sentry can't take now waits for the next one.
func (r *Reporter) Flush(ctx context.Context) {
	if r == nil {
		return
	}
	r.sending.Lock()
	defer r.sending.Unlock()
	switch r.opts.Choice() {
	case On:
	case Off:
		r.discard()
		return
	default:
		return
	}
	r.mu.Lock()
	waiting, held := r.waiting(), r.opts.Now().Before(r.notBefore)
	r.mu.Unlock()
	if held {
		return
	}
	for _, name := range waiting {
		if r.opts.Choice() != On {
			// Turned off meanwhile: ChoiceChanged has the next Flush delete the rest.
			return
		}
		data, err := os.ReadFile(r.path(name))
		if err != nil {
			continue
		}
		done, wait := r.to.send(ctx, r.opts.Client, data, r.opts.Now())
		if !done {
			r.mu.Lock()
			r.notBefore = r.opts.Now().Add(wait)
			r.mu.Unlock()
			return
		}
		_ = os.Remove(r.path(name))
	}
}

func (r *Reporter) discard() {
	r.mu.Lock()
	defer r.mu.Unlock()
	// What was sent today stays known: turning them on again repeats nothing.
	for _, name := range r.waiting() {
		_ = os.Remove(r.path(name))
	}
}

// waiting is the reports not sent yet, oldest first.
func (r *Reporter) waiting() []string {
	entries, _ := os.ReadDir(r.opts.Dir)
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), waitingSuffix) {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names
}

func (r *Reporter) sent() map[string]time.Time {
	sent := map[string]time.Time{}
	if data, err := os.ReadFile(r.path(sentFile)); err == nil && json.Unmarshal(data, &sent) != nil {
		return map[string]time.Time{}
	}
	return sent
}

func (r *Reporter) path(name string) string { return filepath.Join(r.opts.Dir, name) }

func (r *Reporter) write(name string, data []byte) error { return appdir.Replace(r.path(name), data) }

func eventID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return hex.EncodeToString(b)
}
