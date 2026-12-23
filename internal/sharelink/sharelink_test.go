package sharelink

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/vnet"
	"github.com/pion/webrtc/v4"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
)

func decodeSecret(text string, s *Secret) error {
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err == nil && copy(s[:], raw) != len(s) {
		err = errors.New("the secret is short")
	}
	return err
}

func writeFile(t *testing.T, size int) (path, sum string) {
	t.Helper()
	data := make([]byte, size)
	rand.New(rand.NewSource(int64(size))).Read(data)
	path = filepath.Join(t.TempDir(), "trailer final.mp4")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	return path, hex.EncodeToString(digest[:])
}

// lan is an app and two browsers on one network.
func lan(t *testing.T) (app, browser, other *vnet.Net) {
	t.Helper()
	n := newNetwork(t)
	app, browser, other = n.host(t, "10.1.0.2"), n.host(t, "10.1.0.3"), n.host(t, "10.1.0.4")
	n.start(t)
	return app, browser, other
}

func TestAFileArrivesWhole(t *testing.T) {
	app, browser, _ := lan(t)
	for name, size := range map[string]int{"empty": 0, "one byte": 1, "a few blocks": 9<<20 + 7} {
		t.Run(name, func(t *testing.T) {
			path, sum := writeFile(t, size)
			s := startShare(t, app, path)
			p := s.visit(t, browser)
			file := p.hear(t, msgFile)
			if file.Name != "trailer final.mp4" || file.Size == nil || *file.Size != int64(size) || file.Connection != ConnectionLANIPv4 {
				t.Errorf("the page was told %+v", file)
			}
			p.say(t, message{Type: msgStart, Browser: "Chrome 143, Windows"})
			if got := p.download(t, int64(size)); got != sum {
				t.Errorf("the file arrived with hash %s, want %s", got, sum)
			}
			r := s.result(t)
			if r.Outcome != OutcomeDone || r.Bytes != int64(size) || r.Browser != "Chrome 143, Windows" || r.Connection != ConnectionLANIPv4 {
				t.Errorf("result = %+v", r)
			}
			if s.progress != int64(size) {
				t.Errorf("progress ended at %d of %d", s.progress, size)
			}
		})
	}
}

func TestTheLinkServesTheNextDownload(t *testing.T) {
	app, browser, other := lan(t)
	path, sum := writeFile(t, 1<<20)
	s := startShare(t, app, path)
	for _, host := range []*vnet.Net{browser, other} {
		p := s.visit(t, host)
		p.hear(t, msgFile)
		p.say(t, message{Type: msgStart})
		if got := p.download(t, 1<<20); got != sum {
			t.Errorf("hash = %s, want %s", got, sum)
		}
		if r := s.result(t); r.Outcome != OutcomeDone {
			t.Errorf("result = %+v", r)
		}
	}
}

func TestAWrongSecretIsRefusedAndTheLinkStays(t *testing.T) {
	app, browser, _ := lan(t)
	path, _ := writeFile(t, 10)
	s := startShare(t, app, path)
	p := openPage(t, browser)
	offer := p.offer(t)
	for name, mac := range map[string]string{
		"another secret": Secret{1}.offerMAC(offer),
		"another offer":  s.secret.offerMAC(offer + "x"),
		"none":           "",
	} {
		if a := s.server.offer(t, offer, mac); a.Refused != apiclient.ShareRefusedSecret || a.SDP != "" {
			t.Errorf("%s: answer = %+v, want it refused", name, a)
		}
	}
	s.visit(t, browser).hear(t, msgFile)
}

// The page never acknowledges, as one on a slow disk.
func TestAPageThatWritesSlowlyHoldsOnlyTheWindow(t *testing.T) {
	app, browser, _ := lan(t)
	path, _ := writeFile(t, window+4<<20)
	s := startShare(t, app, path, func(l *Link) { l.limits.stall = 2 * time.Second })
	p := s.visit(t, browser)
	p.hear(t, msgFile)
	p.say(t, message{Type: msgStart})
	if r := s.result(t); r.Outcome != OutcomeStalled {
		t.Errorf("result = %+v, want the download ended as stalled", r)
	}
	if stop := p.hear(t, msgStop); stop.Reason != stopStalled {
		t.Errorf("the page was told %+v", stop)
	}
	<-p.closed
	var held int
	for len(p.chunks) > 0 {
		held += len(<-p.chunks)
	}
	if held != window {
		t.Errorf("the page holds %d bytes without having written one, want %d", held, window)
	}
}

// Acks that hardly move the download don't keep it, and the link then takes another visit.
func TestADownloadThatBarelyMovesFreesTheLink(t *testing.T) {
	app, browser, other := lan(t)
	path, sum := writeFile(t, window+4<<20)
	s := startShare(t, app, path, func(l *Link) { l.limits.stall = 2 * time.Second })
	p := s.visit(t, browser)
	p.hear(t, msgFile)
	p.say(t, message{Type: msgStart})
	<-p.chunks
	acks := time.NewTicker(100 * time.Millisecond)
	defer acks.Stop()
	for acked, ended := int64(1), false; !ended; acked++ {
		select {
		case r := <-s.ended:
			if r.Outcome != OutcomeStalled {
				t.Errorf("result = %+v", r)
			}
			ended = true
		case <-acks.C:
			_ = say(p.dc, message{Type: msgAck, Bytes: acked})
		case <-time.After(15 * time.Second):
			t.Fatal("the download never ended")
		}
		if acked > 100 {
			t.Fatal("the download went on after 10 seconds")
		}
	}
	if stop := p.hear(t, msgStop); stop.Reason != stopStalled {
		t.Errorf("the page was told %+v", stop)
	}
	next := s.visit(t, other)
	next.hear(t, msgFile)
	next.say(t, message{Type: msgStart})
	if got := next.download(t, window+4<<20); got != sum {
		t.Errorf("hash = %s, want %s", got, sum)
	}
}

func TestAPageThatNeverSaysDoneEnds(t *testing.T) {
	app, browser, _ := lan(t)
	path, _ := writeFile(t, 100)
	s := startShare(t, app, path, func(l *Link) { l.limits.stall = 2 * time.Second })
	p := s.visit(t, browser)
	p.hear(t, msgFile)
	p.say(t, message{Type: msgStart})
	p.hear(t, msgEnd)
	p.say(t, message{Type: msgAck, Bytes: 100})
	if r := s.result(t); r.Outcome != OutcomeStalled {
		t.Errorf("result = %+v", r)
	}
}

// Whoever is only reading the name may take as long as they want: nobody waits for them.
func TestWaitingToClickHasNoLimit(t *testing.T) {
	app, browser, _ := lan(t)
	path, sum := writeFile(t, 100)
	s := startShare(t, app, path, func(l *Link) { l.limits.stall = 200 * time.Millisecond })
	p := s.visit(t, browser)
	p.hear(t, msgFile)
	time.Sleep(time.Second)
	p.say(t, message{Type: msgStart})
	if got := p.download(t, 100); got != sum {
		t.Errorf("hash = %s, want %s", got, sum)
	}
}

func TestEachSideCanCancel(t *testing.T) {
	app, browser, _ := lan(t)
	path, _ := writeFile(t, window+4<<20)
	start := func(t *testing.T) (*share, *page) {
		s := startShare(t, app, path)
		p := s.visit(t, browser)
		p.hear(t, msgFile)
		p.say(t, message{Type: msgStart})
		<-p.chunks
		return s, p
	}
	t.Run("the sender", func(t *testing.T) {
		s, p := start(t)
		s.cancel()
		if stop := p.hear(t, msgStop); stop.Reason != stopCancelled {
			t.Errorf("the page was told %+v", stop)
		}
		if r := s.result(t); r.Outcome != OutcomeCancelled {
			t.Errorf("result = %+v", r)
		}
		if err := <-s.over; !errors.Is(err, context.Canceled) {
			t.Errorf("Run = %v", err)
		}
		if id := <-s.server.deleted; id != "link-1" {
			t.Errorf("deleted %q", id)
		}
	})
	t.Run("the page", func(t *testing.T) {
		s, p := start(t)
		p.say(t, message{Type: msgStop, Reason: stopCancelled})
		if r := s.result(t); r.Outcome != OutcomeRefused {
			t.Errorf("result = %+v", r)
		}
		s.visit(t, browser).hear(t, msgFile)
	})
	t.Run("the page, unable to write", func(t *testing.T) {
		s, p := start(t)
		p.say(t, message{Type: msgStop, Reason: stopDisk})
		if r := s.result(t); r.Outcome != OutcomeDisk {
			t.Errorf("result = %+v", r)
		}
	})
	t.Run("the page, by vanishing", func(t *testing.T) {
		s, p := start(t)
		_ = p.pc.Close()
		if r := s.result(t); r.Outcome != OutcomeDropped {
			t.Errorf("result = %+v", r)
		}
	})
}

func TestABrowserThatCantHoldTheFileSaysSo(t *testing.T) {
	app, browser, _ := lan(t)
	path, _ := writeFile(t, 10)
	s := startShare(t, app, path)
	p := s.visit(t, browser)
	p.hear(t, msgFile)
	p.say(t, message{Type: msgStop, Reason: stopTooLarge, Browser: "Firefox 146, Linux"})
	if r := s.result(t); r.Outcome != OutcomeTooLarge || r.Browser != "Firefox 146, Linux" {
		t.Errorf("result = %+v", r)
	}
}

func TestOneDownloadAtATime(t *testing.T) {
	app, browser, other := lan(t)
	path, _ := writeFile(t, window+4<<20)
	s := startShare(t, app, path)

	idle := s.visit(t, browser)
	idle.hear(t, msgFile)
	p := s.visit(t, other)
	if stop := idle.hear(t, msgStop); stop.Reason != stopReplaced {
		t.Errorf("the page left behind was told %+v", stop)
	}
	if r := s.result(t); r.Outcome != OutcomeLeft {
		t.Errorf("result = %+v", r)
	}

	p.hear(t, msgFile)
	p.say(t, message{Type: msgStart})
	<-p.chunks
	late := openPage(t, browser)
	offer := late.offer(t)
	if a := s.server.offer(t, offer, s.secret.offerMAC(offer)); a.Refused != apiclient.ShareRefusedBusy {
		t.Errorf("answer during a download = %+v, want it refused as busy", a)
	}
}

func TestAChangedFileIsNotSent(t *testing.T) {
	app, browser, _ := lan(t)
	for name, change := range map[string]func(path string) error{
		"gone":      os.Remove,
		"rewritten": func(path string) error { return os.WriteFile(path, []byte("other"), 0o600) },
		"touched":   func(path string) error { return os.Chtimes(path, time.Now(), time.Now().Add(time.Hour)) },
	} {
		t.Run(name, func(t *testing.T) {
			path, _ := writeFile(t, 100)
			s := startShare(t, app, path)
			p := s.visit(t, browser)
			p.hear(t, msgFile)
			if err := change(path); err != nil {
				t.Fatal(err)
			}
			p.say(t, message{Type: msgStart})
			if stop := p.hear(t, msgStop); stop.Reason != stopFileChanged {
				t.Errorf("the page was told %+v", stop)
			}
			if r := s.result(t); r.Outcome != OutcomeFileChanged {
				t.Errorf("result = %+v", r)
			}
		})
	}
}

func TestAFileWrittenToDuringTheDownloadIsStopped(t *testing.T) {
	app, browser, _ := lan(t)
	path, _ := writeFile(t, window+1<<20)
	s := startShare(t, app, path)
	p := s.visit(t, browser)
	p.hear(t, msgFile)
	p.say(t, message{Type: msgStart})
	var got int64
	for got < window {
		got += int64(len(<-p.chunks))
	}
	if err := os.Chtimes(path, time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	p.say(t, message{Type: msgAck, Bytes: got})
	if stop := p.hear(t, msgStop); stop.Reason != stopFileChanged {
		t.Errorf("the page was told %+v", stop)
	}
}

// The news that the page is gone must not hide what it said as it went.
func TestTheLastWordIsHeard(t *testing.T) {
	app, browser, _ := lan(t)
	path, _ := writeFile(t, 100)
	s := startShare(t, app, path)
	for range 10 {
		p := s.visit(t, browser)
		p.hear(t, msgFile)
		p.say(t, message{Type: msgStart})
		p.hear(t, msgEnd)
		p.say(t, message{Type: msgDone})
		// The app may close first, which leaves the amount as it was.
		for end := time.Now().Add(50 * time.Millisecond); p.dc.BufferedAmount() > 0 && time.Now().Before(end); {
			time.Sleep(time.Millisecond)
		}
		_ = p.pc.Close()
		if r := s.result(t); r.Outcome != OutcomeDone {
			t.Fatalf("result = %+v", r)
		}
	}
}

func TestASignedOfferTheAppCantReadIsRefused(t *testing.T) {
	app, _, _ := lan(t)
	path, _ := writeFile(t, 10)
	s := startShare(t, app, path)
	if a := s.server.offer(t, "garbage", s.secret.offerMAC("garbage")); a.Refused != apiclient.ShareRefusedFailed {
		t.Errorf("answer = %+v", a)
	}
}

func TestBothSidesKnowWithin30Seconds(t *testing.T) {
	if total := defaultLimits.answer + defaultLimits.connect; total >= 30*time.Second {
		t.Errorf("without a path the app takes %s", total)
	}
}

func TestAPageThatBreaksTheProtocolIsDropped(t *testing.T) {
	app, browser, _ := lan(t)
	path, _ := writeFile(t, 100)
	s := startShare(t, app, path)
	p := s.visit(t, browser)
	p.hear(t, msgFile)
	p.say(t, message{Type: msgStart, Browser: strings.Repeat("x\n<b>", 100)})
	p.say(t, message{Type: msgAck, Bytes: 1 << 40})
	r := s.result(t)
	if r.Outcome != OutcomeDropped {
		t.Errorf("result = %+v", r)
	}
	if len(r.Browser) > maxBrowser || strings.ContainsAny(r.Browser, "\n<") {
		t.Errorf("the report took the browser's name as %q", r.Browser)
	}
}

func TestADownloadFinishesAfterTheServersLinkEnds(t *testing.T) {
	app, browser, _ := lan(t)
	path, sum := writeFile(t, 6<<20)
	s := startShare(t, app, path)
	p := s.visit(t, browser)
	p.hear(t, msgFile)
	p.say(t, message{Type: msgStart})
	<-s.started
	close(s.server.gone)
	select {
	case err := <-s.over:
		t.Fatalf("Run returned %v during a download", err)
	case <-time.After(200 * time.Millisecond):
	}
	if got := p.download(t, 6<<20); got != sum {
		t.Errorf("hash = %s, want %s", got, sum)
	}
	if r := s.result(t); r.Outcome != OutcomeDone {
		t.Errorf("result = %+v", r)
	}
	if err := <-s.over; !errors.Is(err, ErrGone) {
		t.Errorf("Run = %v", err)
	}
}

// A room address leads through the relay, so it is no path even when it is the only one, whether
// the browser offers it or the app first hears it in a packet.
func TestTheRoomsAreNeverAPath(t *testing.T) {
	path, _ := writeFile(t, 10)
	for name, hide := range map[string]bool{"offered": false, "heard in a packet": true} {
		t.Run(name, func(t *testing.T) {
			n := newNetwork(t)
			app, browser := n.host(t, "10.1.0.2", "10.20.3.4"), n.host(t, "10.20.3.1")
			n.start(t)
			s := startShare(t, app, path)
			p := openPage(t, browser)
			offer := p.offer(t)
			if !strings.Contains(offer, "10.20.3.1") {
				t.Fatalf("the browser did not offer its room address:\n%s", offer)
			}
			if hide {
				offer = withoutCandidates(offer)
			}
			a := s.server.offer(t, offer, s.secret.offerMAC(offer))
			p.accept(t, s.secret, offer, a)
			if strings.Contains(a.SDP, "10.20.") || !strings.Contains(a.SDP, "10.1.0.2") {
				t.Errorf("the answer's addresses are not only the direct ones:\n%s", a.SDP)
			}
			if r := s.result(t); r.Outcome != OutcomeNoPath {
				t.Errorf("result = %+v, want no path", r)
			}
		})
	}
}

func withoutCandidates(sdp string) string {
	var kept []string
	for _, line := range strings.Split(sdp, "\r\n") {
		if !strings.HasPrefix(line, "a=candidate") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\r\n")
}

// tunnels is a host with one real interface, the rooms' and the Discord tunnel's.
type tunnels struct{ *vnet.Net }

func (h tunnels) Interfaces() ([]*transport.Interface, error) {
	var all []*transport.Interface
	for name, addr := range map[string]string{"eth0": "10.1.0.2", "shade0": "10.77.0.2", "wg-discord": "10.9.0.7"} {
		i := transport.NewInterface(net.Interface{Index: 1, MTU: 1420, Name: name, Flags: net.FlagUp | net.FlagMulticast})
		i.AddAddress(&net.IPNet{IP: net.ParseIP(addr), Mask: net.CIDRMask(24, 32)})
		all = append(all, i)
	}
	return all, nil
}

func TestTunnelInterfacesAreNeverCandidates(t *testing.T) {
	n := newNetwork(t)
	app, browser := tunnels{n.host(t, "10.1.0.2", "10.77.0.2", "10.9.0.7")}, n.host(t, "10.1.0.3")
	n.start(t)
	v, err := newVisit(Content{}, defaultLimits, *appEngine(app), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer v.pc.Close()
	sdp, err := v.answer(t.Context(), openPage(t, browser).offer(t))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sdp, "10.77.0.2") || strings.Contains(sdp, "10.9.0.7") || !strings.Contains(sdp, "10.1.0.2") {
		t.Errorf("the candidates are not only the network's:\n%s", sdp)
	}
}

// On a PC with the rooms on, this is the check against the real interfaces.
func TestThisPCOffersNoRoomAddress(t *testing.T) {
	v, err := newVisit(Content{}, defaultLimits, settings(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer v.pc.Close()
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if _, err := pc.CreateDataChannel("file", nil); err != nil {
		t.Fatal(err)
	}
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	sdp, err := v.answer(t.Context(), offer.SDP)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sdp, " 10.20.") {
		t.Errorf("a room address is a candidate:\n%s", sdp)
	}
}

func TestClassify(t *testing.T) {
	for _, c := range []struct {
		local, remote string
		want          Connection
	}{
		{"192.168.0.3", "192.168.0.9", ConnectionLANIPv4},
		{"192.168.0.3", "203.0.113.9", ConnectionInternetIPv4},
		{"2001:db8:1:2::3", "2001:db8:1:2::9", ConnectionLANIPv6},
		{"2001:db8:1:2::3", "2001:db8:9:9::9", ConnectionInternetIPv6},
		{"fd00::3", "fd00:1::9", ConnectionLANIPv6},
		{"192.168.0.3", "0b7c2c1e-6b1d-4a3e-9a55-1f0f3a3a7c11.local", ConnectionLANIPv4},
		{"2001:db8:1:2::3", "0b7c2c1e-6b1d-4a3e-9a55-1f0f3a3a7c11.local", ConnectionLANIPv6},
		{"192.168.0.3", "", ""},
	} {
		if got := classify(c.local, c.remote); got != c.want {
			t.Errorf("%s to %s = %s, want %s", c.local, c.remote, got, c.want)
		}
	}
}

// share-link.js signs the same way (site/share-link.test.mjs).
func TestSignaturesMatchTheContract(t *testing.T) {
	var c struct {
		Secret    string `json:"secret"`
		Offer     string `json:"offer"`
		OfferMAC  string `json:"offer_mac"`
		Answer    string `json:"answer"`
		AnswerMAC string `json:"answer_mac"`
	}
	if err := json.Unmarshal(contracttest.Read(t, "share-link-mac.json"), &c); err != nil {
		t.Fatal(err)
	}
	var secret Secret
	if err := decodeSecret(c.Secret, &secret); err != nil {
		t.Fatal(err)
	}
	if secret.String() != c.Secret {
		t.Errorf("the secret reads %q, want %q", secret, c.Secret)
	}
	if got := secret.offerMAC(c.Offer); got != c.OfferMAC {
		t.Errorf("offer MAC = %s, want %s", got, c.OfferMAC)
	}
	if got := secret.answerMAC(c.Offer, c.Answer); got != c.AnswerMAC {
		t.Errorf("answer MAC = %s, want %s", got, c.AnswerMAC)
	}
}

func TestMessagesMatchTheContract(t *testing.T) {
	contracttest.AssertRoundTrip[map[string]message](t, "share-link-messages.json")
}
