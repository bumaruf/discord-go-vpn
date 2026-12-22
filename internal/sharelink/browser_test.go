package sharelink

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/logging"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/vnet"
	"github.com/pion/webrtc/v4"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
)

// fakeServer is provisiond's side of one link, in memory.
type fakeServer struct {
	visits  chan apiclient.ShareVisit
	answers map[string]chan apiclient.ShareAnswer
	mu      sync.Mutex
	last    int
	deleted chan string
	// gone answers 404, as a server that restarted.
	gone chan struct{}
}

func newFakeServer() *fakeServer {
	return &fakeServer{
		visits: make(chan apiclient.ShareVisit, 8), answers: map[string]chan apiclient.ShareAnswer{},
		deleted: make(chan string, 1), gone: make(chan struct{}),
	}
}

func (s *fakeServer) CreateShareLink(context.Context) (apiclient.ShareLink, error) {
	return apiclient.ShareLink{ID: "link-1", ExpiresAt: time.Now().Add(time.Hour).Format(time.RFC3339)}, nil
}

func (s *fakeServer) DeleteShareLink(_ context.Context, id string) error {
	s.deleted <- id
	return nil
}

func (s *fakeServer) NextShareVisit(ctx context.Context, _ string) (apiclient.ShareVisit, bool, error) {
	select {
	case v := <-s.visits:
		return v, true, nil
	case <-s.gone:
		return apiclient.ShareVisit{}, false, &apiclient.Error{Status: http.StatusNotFound}
	case <-time.After(50 * time.Millisecond):
		return apiclient.ShareVisit{}, false, nil
	case <-ctx.Done():
		return apiclient.ShareVisit{}, false, ctx.Err()
	}
}

func (s *fakeServer) AnswerShareVisit(_ context.Context, _, visit string, answer apiclient.ShareAnswer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[visit] <- answer
	return nil
}

func (s *fakeServer) offer(t *testing.T, sdp, mac string) apiclient.ShareAnswer {
	t.Helper()
	s.mu.Lock()
	s.last++
	id := string(rune('a' + s.last))
	answer := make(chan apiclient.ShareAnswer, 1)
	s.answers[id] = answer
	s.mu.Unlock()
	s.visits <- apiclient.ShareVisit{Visit: id, SDP: sdp, MAC: mac}
	select {
	case a := <-answer:
		return a
	case <-time.After(10 * time.Second):
		t.Fatal("the app never answered the offer")
		return apiclient.ShareAnswer{}
	}
}

// network is a virtual LAN, 10.0.0.0/8 so one of its hosts can hold a room address too.
type network struct {
	router *vnet.Router
}

func newNetwork(t *testing.T) *network {
	t.Helper()
	router, err := vnet.NewRouter(&vnet.RouterConfig{CIDR: "10.0.0.0/8", LoggerFactory: logging.NewDefaultLoggerFactory()})
	if err != nil {
		t.Fatal(err)
	}
	return &network{router: router}
}

func (n *network) host(t *testing.T, addrs ...string) *vnet.Net {
	t.Helper()
	host, err := vnet.NewNet(&vnet.NetConfig{StaticIPs: addrs})
	if err != nil {
		t.Fatal(err)
	}
	if err := n.router.AddNet(host); err != nil {
		t.Fatal(err)
	}
	return host
}

func (n *network) start(t *testing.T) {
	t.Helper()
	if err := n.router.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = n.router.Stop() })
}

// appEngine is the real engine on a virtual network.
func appEngine(host transport.Net) *webrtc.SettingEngine {
	e := settings()
	e.SetNet(host)
	e.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	e.SetICETimeouts(time.Second, 2*time.Second, 200*time.Millisecond)
	return &e
}

// page is the browser's side, as site/public/share.js.
type page struct {
	pc       *webrtc.PeerConnection
	dc       *webrtc.DataChannel
	messages chan message
	chunks   chan []byte
	closed   chan struct{}
}

func openPage(t *testing.T, host transport.Net) *page {
	t.Helper()
	var e webrtc.SettingEngine
	e.SetNet(host)
	e.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	e.SetICETimeouts(time.Second, 2*time.Second, 200*time.Millisecond)
	pc, err := webrtc.NewAPI(webrtc.WithSettingEngine(e)).NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	dc, err := pc.CreateDataChannel("file", nil)
	if err != nil {
		t.Fatal(err)
	}
	p := &page{pc: pc, dc: dc, messages: make(chan message, 16), chunks: make(chan []byte, 1<<16), closed: make(chan struct{})}
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		if !m.IsString {
			p.chunks <- m.Data
			return
		}
		var got message
		if err := json.Unmarshal(m.Data, &got); err != nil {
			t.Errorf("the app sent %q", m.Data)
		}
		p.messages <- got
	})
	dc.OnClose(func() { close(p.closed) })
	return p
}

func (p *page) offer(t *testing.T) string {
	t.Helper()
	offer, err := p.pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := webrtc.GatheringCompletePromise(p.pc)
	if err := p.pc.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	<-gathered
	return p.pc.LocalDescription().SDP
}

func (p *page) accept(t *testing.T, secret Secret, offer string, a apiclient.ShareAnswer) {
	t.Helper()
	if a.Refused != "" {
		t.Fatalf("the app refused the visit: %s", a.Refused)
	}
	if a.MAC != secret.answerMAC(offer, a.SDP) {
		t.Fatal("the answer is not signed with the link's secret")
	}
	if err := p.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: a.SDP}); err != nil {
		t.Fatal(err)
	}
}

func (p *page) say(t *testing.T, m message) {
	t.Helper()
	if err := say(p.dc, m); err != nil {
		t.Fatalf("page saying %+v: %v", m, err)
	}
}

func (p *page) hear(t *testing.T, want string) message {
	t.Helper()
	select {
	case m := <-p.messages:
		if m.Type != want {
			t.Fatalf("the app said %+v, want %s", m, want)
		}
		return m
	case <-time.After(10 * time.Second):
		t.Fatalf("the app never said %s", want)
		return message{}
	}
}

// download writes everything the app sends, acknowledging as the real page does.
func (p *page) download(t *testing.T, size int64) string {
	t.Helper()
	hash := sha256.New()
	var written, acked int64
	for written < size {
		select {
		case chunk := <-p.chunks:
			hash.Write(chunk)
			written += int64(len(chunk))
		case <-time.After(10 * time.Second):
			t.Fatalf("the file stopped at %d of %d bytes", written, size)
		}
		if written-acked >= 4<<20 {
			p.say(t, message{Type: msgAck, Bytes: written})
			acked = written
		}
	}
	end := p.hear(t, msgEnd)
	sum := hex.EncodeToString(hash.Sum(nil))
	if end.SHA256 != sum {
		t.Errorf("the app says the hash is %s, the bytes hash to %s", end.SHA256, sum)
	}
	p.say(t, message{Type: msgDone})
	return sum
}

// share runs a link of file on host and reports what happens to it.
type share struct {
	server  *fakeServer
	link    *Link
	secret  Secret
	url     string
	ended   chan Result
	started chan struct{}
	over    chan error
	cancel  context.CancelFunc

	mu       sync.Mutex
	progress int64
}

func startShare(t *testing.T, host transport.Net, path string, change ...func(*Link)) *share {
	t.Helper()
	content, err := Collect([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	s := &share{
		server: newFakeServer(), ended: make(chan Result, 8), started: make(chan struct{}, 64), over: make(chan error, 1),
	}
	ready := make(chan string, 1)
	s.link = &Link{
		API: s.server, Content: content, Site: "https://site.example",
		engine: appEngine(host), limits: limits{answer: 8 * time.Second, connect: 3 * time.Second, stall: 5 * time.Second},
		Events: Events{
			Ready:   func(url string, _ time.Time) { ready <- url },
			Started: func() { s.started <- struct{}{} },
			Progress: func(sent int64) {
				s.mu.Lock()
				s.progress = sent
				s.mu.Unlock()
			},
			Ended: func(r Result) { s.ended <- r },
		},
	}
	for _, f := range change {
		f(s.link)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		s.over <- s.link.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-stopped
	})
	s.url = <-ready
	_, fragment, _ := strings.Cut(s.url, "/share#link-1.")
	if err := decodeSecret(fragment, &s.secret); err != nil {
		t.Fatalf("the link is %q: %v", s.url, err)
	}
	return s
}

// visit opens the link in a page and connects it.
func (s *share) visit(t *testing.T, host transport.Net) *page {
	t.Helper()
	p := openPage(t, host)
	offer := p.offer(t)
	p.accept(t, s.secret, offer, s.server.offer(t, offer, s.secret.offerMAC(offer)))
	return p
}

func (s *share) result(t *testing.T) Result {
	t.Helper()
	select {
	case r := <-s.ended:
		return r
	case <-time.After(15 * time.Second):
		t.Fatal("the visit never ended")
		return Result{}
	}
}
