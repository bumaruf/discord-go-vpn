//go:build linux && !android

package service

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/supervisor"
	"github.com/bumaruf/discord-go-vpn/internal/transport"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

var errGitHubDown = errors.New("GitHub is down")

// releases is where the bench's service finds newer releases, on the bench's clock.
type releases struct {
	mu         sync.Mutex
	version    string // empty: nothing newer
	err        error
	takes      time.Duration
	installErr error
	looks      []time.Time
	channels   []update.Channel
}

func (r *releases) set(change func(*releases)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	change(r)
}

func (r *releases) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.looks)
}

func (r *releases) Download(ctx context.Context, channel update.Channel, progress update.Progress) (string, error) {
	r.mu.Lock()
	r.looks, r.channels = append(r.looks, time.Now()), append(r.channels, channel)
	takes := r.takes
	r.mu.Unlock()
	if takes > 0 {
		progress("v2.0.1", 40, 100)
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(takes):
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return "", r.err
	}
	return r.version, nil
}

func (r *releases) Install() (*update.Installed, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.installErr != nil {
		return nil, r.installErr
	}
	return &update.Installed{Version: r.version}, nil
}

// bench is a service whose clients connect in memory, so synctest's clock runs it.
type bench struct {
	*releases
	t       *testing.T
	service *Service
	conns   chan net.Conn
	iface   roomsIface
	// discord counts how many times it was reopened outside the tunnel.
	discord atomic.Int32
	left    chan *update.Installed
	tunnel  *benchTunnel
}

// benchTunnel is every tunnel of a bench: what runs in it, and whether it works.
type benchTunnel struct {
	fakeTransport
	opened        atomic.Int32
	empty, fallen atomic.Bool
}

func (b *benchTunnel) Open(string) (string, error) { b.opened.Add(1); return "", nil }
func (b *benchTunnel) Empty() bool                 { return b.empty.Load() }
func (b *benchTunnel) Ready() error {
	if b.fallen.Swap(false) {
		return errors.New("fell")
	}
	return nil
}

type openGate struct{}

func (openGate) acceptable(net.Conn) bool     { return true }
func (openGate) useSession(map[string]string) {}
func (openGate) cleanup()                     {}

type memoryListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *memoryListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}
func (l *memoryListener) Close() error { l.once.Do(func() { close(l.closed) }); return nil }
func (*memoryListener) Addr() net.Addr { return nil }

// noServer refuses the connections that measure the RTT at once, without a name to resolve.
const noServer = "https://127.0.0.1:1"

// leasing answers the account's requests in memory: a real connection would stop the clock.
type leasing struct{ down atomic.Bool }

func (l *leasing) RoundTrip(req *http.Request) (*http.Response, error) {
	if l.down.Load() {
		return nil, errors.New("no route")
	}
	body := `{}`
	if req.URL.Path == "/v2/lease" {
		body = `{"id":"l1","address":"10.9.0.12/32","dns":"10.9.0.1",` +
			`"server_pubkey":"xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=","endpoint":"203.0.113.10:51820","ttl_seconds":180}`
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

// onBench runs test on the fake clock, after setup and with the service just started.
func onBench(t *testing.T, setup func(*releases), test func(*bench)) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	real := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = real })
	synctest.Test(t, func(t *testing.T) {
		b := &bench{releases: &releases{}, t: t, conns: make(chan net.Conn), iface: newRoomsIface(), left: make(chan *update.Installed, 1), tunnel: &benchTunnel{}}
		setup(b.releases)
		http.DefaultTransport = &leasing{}
		ctx, cancel := context.WithCancel(context.Background())
		b.service = newService(ctx, Options{
			Version: "v2.0.0", Updates: b.releases,
			NewTransport: func(routing.Mode, transport.Reporter) (transport.Transport, error) { return b.tunnel, nil },
			RestartDiscord: func(string) (string, error) {
				b.discord.Add(1)
				return "", nil
			},
			RoomsAPI:  func(string, string) roomsupervisor.API { return &roomsAPI{} },
			OpenRooms: func() (roomsupervisor.Interface, error) { return b.iface, nil },
		}, openGate{})
		done := make(chan struct{})
		go func() {
			b.left <- b.service.run(&memoryListener{conns: b.conns, closed: make(chan struct{})})
			close(done)
		}()
		synctest.Wait()
		test(b)
		cancel()
		<-done
		synctest.Wait()
	})
}

func (b *bench) after(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func (b *bench) staysFor(d time.Duration, why string) {
	b.t.Helper()
	b.after(d)
	select {
	case installed := <-b.left:
		b.t.Fatalf("left for %+v within %s, %s", installed, d, why)
	default:
	}
}

func (b *bench) leavesWithin(d time.Duration, why string) {
	b.t.Helper()
	b.after(d)
	select {
	case installed := <-b.left:
		if installed == nil || installed.Version == "" {
			b.t.Fatalf("ended with %+v", installed)
		}
		// For the end of onBench.
		b.left <- nil
	default:
		b.t.Fatalf("still the old version %s after %s", d, why)
	}
}

// window is a client that keeps what the service told it.
type window struct {
	b    *bench
	conn *control.Conn
	mu   sync.Mutex
	seen []control.Event
}

func (b *bench) window() *window {
	ours, theirs := net.Pipe()
	w := &window{b: b, conn: control.NewConn(ours)}
	b.conns <- theirs
	go func() {
		for {
			var ev control.Event
			if w.conn.Receive(&ev) != nil {
				return
			}
			if ev.Reading != nil {
				continue
			}
			w.mu.Lock()
			w.seen = append(w.seen, ev)
			w.mu.Unlock()
		}
	}()
	b.t.Cleanup(func() { _ = w.conn.Close() })
	synctest.Wait()
	return w
}

func (w *window) send(req control.Request) {
	w.b.t.Helper()
	if err := w.conn.Send(req); err != nil {
		w.b.t.Fatal(err)
	}
	synctest.Wait()
}

func (w *window) close() {
	_ = w.conn.Close()
	synctest.Wait()
}

func (w *window) connect() {
	w.send(control.Request{Op: control.OpConnect, Account: &control.AccountSession{Server: noServer, Session: "gvs_a", Label: "pc"}})
}

func (w *window) roomsUp() {
	w.send(control.Request{Op: control.OpRoomsUp, Rooms: &control.AccountSession{Server: noServer, Session: "gvs_a", Label: "pc"}})
}

// progress lists the steps the start told, each once.
func (w *window) progress() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	for _, ev := range w.seen {
		if ev.Status != nil && ev.Status.Progress != "" {
			out = append(out, ev.Status.Progress)
		}
	}
	return out
}

func (w *window) healthy() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	last := false
	for _, ev := range w.seen {
		switch {
		case ev.Status != nil:
			last = ev.Status.State == supervisor.StateHealthy
		case ev.Hello != nil:
			last = false
		}
	}
	return last
}

// play sends packets a second over the rooms until stop.
func (b *bench) play(packets uint64) (stop func()) {
	quit := make(chan struct{})
	go func() {
		for {
			select {
			case <-quit:
				return
			case <-time.After(time.Second):
				b.iface.packets.Add(packets)
			}
		}
	}()
	return func() { close(quit); synctest.Wait() }
}

func (b *bench) publish() { b.set(func(r *releases) { r.version = "v2.0.1" }) }

func nothingNew(*releases)     {}
func newRelease(r *releases)   { r.version = "v2.0.1" }
func gitHubDown(r *releases)   { r.err = errGitHubDown }
func slowRelease(r *releases)  { r.version, r.takes = "v2.0.1", 10*time.Minute }
func takesAWhile(r *releases)  { r.version, r.takes = "v2.0.1", 20*time.Second }
func gitHubSilent(r *releases) { r.err, r.takes = errGitHubDown, 10*time.Second }

func TestTheServiceUpdatesAtItsStartWithNobodyThere(t *testing.T) {
	onBench(t, newRelease, func(b *bench) { b.leavesWithin(0, "starting") })
}

func TestTheServiceLooksAboutOnceAnHour(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		b.after(24 * time.Hour)
		if len(b.looks) < 20 || len(b.looks) > 30 {
			t.Fatalf("%d looks in a day", len(b.looks))
		}
		for i := range len(b.looks) - 1 {
			// The clock is checked once a minute.
			if gap := b.looks[i+1].Sub(b.looks[i]); gap < 50*time.Minute || gap > 71*time.Minute {
				t.Errorf("%s between two looks", gap)
			}
		}
		b.publish()
		b.leavesWithin(71*time.Minute, "a release came out")
	})
}

func TestAWindowConnectingLooksUnlessOneJustDid(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		for range 3 {
			b.after(3 * time.Minute)
			b.window().close()
		}
		if b.count() != 1 {
			t.Fatalf("%d looks, want only the start's", b.count())
		}
		b.after(time.Minute)
		b.publish()
		b.window()
		b.leavesWithin(0, "a window connected")
	})
}

func TestAFailedLookIsTriedAgainLaterAndLater(t *testing.T) {
	onBench(t, gitHubDown, func(b *bench) {
		b.after(6 * time.Hour)
		want := []time.Duration{1, 2, 4, 8, 16, 32, 60, 60}
		for i, minutes := range want {
			if gap := b.looks[i+1].Sub(b.looks[i]); gap != minutes*time.Minute {
				t.Errorf("look %d came %s after the one before, want %d min", i+2, gap, minutes)
			}
		}
		b.set(func(r *releases) { r.err = nil })
		b.publish()
		b.leavesWithin(time.Hour, "GitHub came back")
	})
}

func TestAnUpdateWaitsForTheTunnelToEnd(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		w := b.window()
		w.connect()
		b.after(time.Second)
		if !w.healthy() {
			t.Fatal("the tunnel never came up")
		}
		b.publish()
		b.staysFor(6*time.Hour, "with the tunnel up")
		w.send(control.Request{Op: control.OpDisconnect})
		b.leavesWithin(0, "the tunnel ended")
	})
}

func TestATunnelStartUpdatesFirst(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		w := b.window()
		b.after(2 * time.Minute)
		b.publish()
		w.connect()
		b.leavesWithin(0, "a tunnel start")
		if w.healthy() || b.discord.Load() != 0 {
			t.Error("the update touched Discord")
		}
	})
}

func TestATunnelStartWaitsForADownloadThatFits(t *testing.T) {
	onBench(t, takesAWhile, func(b *bench) {
		w := b.window()
		w.connect()
		b.staysFor(19*time.Second, "still downloading")
		if got := strings.Join(w.progress(), " "); got != "Procurando atualização…" {
			t.Errorf("the start says %q", got)
		}
		b.leavesWithin(time.Second, "the download ended")
	})
}

func TestATunnelStartSaysHowMuchItDownloaded(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		w := b.window()
		b.after(2 * time.Minute)
		b.set(slowRelease)
		w.connect()
		if got := w.progress(); len(got) != 2 || got[1] != "Baixando a versão v2.0.1 (40%)…" {
			t.Errorf("the start says %q", got)
		}
	})
}

func TestASlowDownloadNeitherHoldsNorFailsTheTunnel(t *testing.T) {
	onBench(t, slowRelease, func(b *bench) {
		w := b.window()
		w.connect()
		b.staysFor(29*time.Second, "waiting")
		if w.healthy() {
			t.Fatal("the tunnel came up without waiting")
		}
		b.after(2 * time.Second)
		if !w.healthy() {
			t.Fatal("the tunnel is still waiting for the download")
		}
		b.staysFor(time.Hour, "with the tunnel up")
		w.send(control.Request{Op: control.OpDisconnect})
		b.leavesWithin(0, "the tunnel ended")
	})
}

func TestWithoutGitHubTheTunnelComesUp(t *testing.T) {
	onBench(t, gitHubSilent, func(b *bench) {
		w := b.window()
		w.connect()
		b.after(11 * time.Second)
		if !w.healthy() {
			t.Fatal("the tunnel didn't come up once the look failed")
		}
		w.send(control.Request{Op: control.OpDisconnect})
		w.connect()
		b.after(time.Second)
		if !w.healthy() {
			t.Error("the next start waited for GitHub again")
		}
	})
}

func TestTurningTheTunnelOffWhileItWaitsForAnUpdate(t *testing.T) {
	onBench(t, slowRelease, func(b *bench) {
		w := b.window()
		w.connect()
		w.send(control.Request{Op: control.OpDisconnect})
		if w.connect(); w.healthy() {
			t.Error("the second start didn't wait")
		}
		b.after(31 * time.Second)
		if !w.healthy() || b.count() != 1 {
			t.Errorf("healthy %v after %d looks", w.healthy(), b.count())
		}
	})
}

// Discord is on the normal network and stays there: only a newer release may bring it back.
func TestATunnelThatCannotConnectLetsTheUpdateThrough(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		http.DefaultTransport.(*leasing).down.Store(true)
		w := b.window()
		w.connect()
		b.after(10 * time.Minute)
		b.publish()
		b.leavesWithin(71*time.Minute, "a tunnel that never connects")
		if b.discord.Load() != 0 {
			t.Errorf("Discord was reopened %d times", b.discord.Load())
		}
	})
}

func TestATunnelThatCannotConnectWaitsForAWindowToBringItBack(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		http.DefaultTransport.(*leasing).down.Store(true)
		w := b.window()
		w.connect()
		w.close()
		b.publish()
		b.staysFor(5*time.Hour, "with no window")
		b.window()
		b.leavesWithin(31*time.Second, "a window connected")
	})
}

func TestATunnelWithDiscordClosedLetsTheUpdateThroughAndKeepsItClosed(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		w := b.window()
		w.connect()
		b.publish()
		b.staysFor(2*time.Hour, "with Discord open")
		b.tunnel.empty.Store(true)
		b.staysFor(4*time.Minute, "Discord may be coming back")
		b.tunnel.empty.Store(false)
		b.staysFor(time.Hour, "with Discord open again")
		b.tunnel.empty.Store(true)
		b.leavesWithin(7*time.Minute, "Discord was closed")
		if b.discord.Load() != 0 {
			t.Error("the update opened a Discord the person had quit")
		}
		if !tookDiscordClosed() {
			t.Error("the next service isn't told that Discord was closed")
		}
	})
}

func TestTheTunnelRestoredAfterAnUpdateKeepsDiscordClosed(t *testing.T) {
	setup := func(*releases) {
		if !rememberDiscordClosed() {
			t.Fatal("not remembered")
		}
	}
	onBench(t, setup, func(b *bench) {
		w := b.window()
		w.connect()
		if !w.healthy() || b.tunnel.opened.Load() != 0 {
			t.Fatalf("healthy %v, Discord opened %d times", w.healthy(), b.tunnel.opened.Load())
		}
		w.send(control.Request{Op: control.OpDisconnect})
		w.connect()
		if b.tunnel.opened.Load() != 1 {
			t.Errorf("turning the tunnel on again opened Discord %d times", b.tunnel.opened.Load())
		}
	})
}

// The call is already gone, and the next tunnel would reopen Discord anyway.
func TestATunnelThatFellLetsTheUpdateThrough(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		w := b.window()
		w.connect()
		b.publish()
		b.staysFor(2*time.Hour, "with the tunnel up")
		b.tunnel.fallen.Store(true)
		b.leavesWithin(16*time.Second, "the tunnel fell")
		if b.tunnel.opened.Load() != 1 {
			t.Errorf("Discord was put in %d tunnels", b.tunnel.opened.Load())
		}
	})
}

func TestATunnelThatFellAfterThePersonQuitDiscordKeepsItClosed(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		w := b.window()
		w.connect()
		b.publish()
		b.staysFor(2*time.Hour, "with the tunnel up")
		b.tunnel.empty.Store(true)
		b.tunnel.fallen.Store(true)
		b.leavesWithin(16*time.Second, "the tunnel fell")
		if b.discord.Load() != 0 || !tookDiscordClosed() {
			t.Error("the update opened a Discord the person had quit")
		}
	})
}

func TestAnUpdateWaitsForTheGameInTheRooms(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		b.window().roomsUp()
		stop := b.play(20)
		b.publish()
		b.staysFor(12*time.Hour, "in a game")
		stop()
		b.staysFor(4*time.Minute, "just after a game")
		b.leavesWithin(3*time.Minute, "the game ended")
	})
}

func TestAPauseInTheGameIsNotItsEnd(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		b.window().roomsUp()
		b.play(20)()
		b.publish()
		for range 40 {
			stop := b.play(20)
			b.staysFor(2*time.Minute, "in a game")
			stop()
			b.staysFor(4*time.Minute, "in a pause")
		}
	})
}

func TestRoomsWhereNobodyPlaysDoNotHoldTheUpdate(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		b.window().roomsUp()
		defer b.play(1)()
		b.after(30 * time.Minute)
		b.publish()
		b.leavesWithin(71*time.Minute, "rooms with idle PCs")
	})
}

// At a boot, the window asks for the rooms while the start's look runs.
func TestRoomsThatJustCameUpDoNotHoldTheUpdate(t *testing.T) {
	onBench(t, takesAWhile, func(b *bench) {
		w := b.window()
		w.roomsUp()
		b.after(time.Second)
		w.mu.Lock()
		connected := w.seen[len(w.seen)-1]
		w.mu.Unlock()
		if connected.Rooms == nil || connected.Rooms.State != roomsupervisor.StateConnected {
			t.Errorf("the rooms waited for the look: %+v", connected)
		}
		b.leavesWithin(19*time.Second, "the download ended")
	})
}

func TestRoomsWithNoWindowToBringThemBackHoldTheUpdate(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		w := b.window()
		w.roomsUp()
		w.close()
		b.publish()
		b.staysFor(5*time.Hour, "with no window")
		b.window()
		b.leavesWithin(0, "a window connected")
	})
}

func TestTheRoomsGoingDownLetTheUpdateThrough(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		w := b.window()
		w.roomsUp()
		defer b.play(20)()
		b.publish()
		b.staysFor(2*time.Hour, "in a game")
		w.send(control.Request{Op: control.OpRoomsDown})
		b.leavesWithin(0, "the rooms went down")
	})
}

func TestATunnelStartDuringAGameDoesNotUpdate(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		w := b.window()
		w.roomsUp()
		defer b.play(20)()
		b.after(10 * time.Minute)
		b.publish()
		w.connect()
		b.staysFor(time.Second, "in a game")
		if !w.healthy() {
			t.Error("the tunnel didn't come up")
		}
	})
}

func TestAnUpdateThatCannotBeInstalledIsTriedAgain(t *testing.T) {
	onBench(t, func(r *releases) { r.version, r.installErr = "v2.0.1", errors.New("read-only") }, func(b *bench) {
		b.staysFor(time.Hour, "with nothing installed")
		if n := b.count(); n < 5 || n > 7 {
			t.Errorf("%d looks in an hour of failures", n)
		}
		w := b.window()
		w.connect()
		b.after(time.Second)
		if !w.healthy() {
			t.Error("the service stopped serving")
		}
		w.send(control.Request{Op: control.OpDisconnect})
		b.set(func(r *releases) { r.installErr = nil })
		b.leavesWithin(time.Hour+time.Minute, "it can install again")
	})
}

func TestAChannelChangedDuringALookDropsWhatItFinds(t *testing.T) {
	onBench(t, takesAWhile, func(b *bench) {
		w := b.window()
		w.send(control.Request{Op: control.OpUpdateChannel, UpdateChannel: update.Beta})
		b.leavesWithin(21*time.Second, "the channel changed")
		if len(b.channels) != 2 || b.channels[1] != update.Beta {
			t.Errorf("looked on %v", b.channels)
		}
	})
}

func TestAReleaseOfTheChannelLeftIsNotInstalled(t *testing.T) {
	onBench(t, nothingNew, func(b *bench) {
		w := b.window()
		w.send(control.Request{Op: control.OpUpdateChannel, UpdateChannel: update.Beta})
		w.connect()
		b.publish()
		b.staysFor(2*time.Hour, "with the tunnel up")
		b.set(func(r *releases) { r.version = "" })
		w.send(control.Request{Op: control.OpUpdateChannel, UpdateChannel: update.Stable})
		w.send(control.Request{Op: control.OpDisconnect})
		b.staysFor(3*time.Hour, "back on Stable")
	})
}
