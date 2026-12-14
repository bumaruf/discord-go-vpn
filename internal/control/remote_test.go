package control

import (
	"crypto/sha256"
	"encoding/base64"
	"net"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/startup"
)

func validToken() string {
	return connectiontoken.Token{
		Server:      "https://vpn.example:8443/lease",
		Fingerprint: base64.StdEncoding.EncodeToString(make([]byte, sha256.Size)),
		Invite:      "vpn_64wu72y2-4vjhv8yv-hmanr9te",
	}.String()
}

type recorder struct{ asked int }

func (r *recorder) Step(startup.Step, startup.State, string, float64) {}
func (r *recorder) Tell(string)                                       {}
func (r *recorder) Ask() (string, error)                              { r.asked++; return "", net.ErrClosed }

// fakeService is the service's end of a control connection: the test sends its events and reads
// what the client asked of it.
type fakeService struct {
	t    *testing.T
	conn *Conn
	got  chan Request
}

func newFakeService(t *testing.T) (*fakeService, *Conn) {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
	f := &fakeService{t: t, conn: NewConn(server), got: make(chan Request, 4)}
	go func() {
		for {
			var req Request
			if f.conn.Receive(&req) != nil {
				return
			}
			f.got <- req
		}
	}()
	return f, NewConn(client)
}

func (f *fakeService) send(events ...Event) {
	go func() {
		for _, ev := range events {
			if f.conn.Send(ev) != nil {
				return
			}
		}
	}()
}

func (f *fakeService) next() (Request, bool) {
	select {
	case req := <-f.got:
		return req, true
	case <-time.After(200 * time.Millisecond):
		return Request{}, false
	}
}

func attach(t *testing.T, conn *Conn, r startup.Reporter, token string) *Remote {
	t.Helper()
	rm, _, err := AttachWithToken(conn, r, token)
	if err != nil {
		t.Fatal(err)
	}
	return rm
}

func TestAttachWithTokenStartsAnIdleServiceWithIt(t *testing.T) {
	svc, conn := newFakeService(t)
	svc.send(Event{Hello: &Hello{Phase: PhaseIdle}}, Event{Session: &Session{Leasing: true}})
	attach(t, conn, &recorder{}, validToken())
	if req, ok := svc.next(); !ok || req.Op != OpConnect || req.Token != validToken() {
		t.Errorf("request = %+v, want OpConnect with the token", req)
	}
	if req, ok := svc.next(); ok {
		t.Errorf("then %+v, want nothing more", req)
	}
}

func TestAttachWithTokenAnswersAServiceAskingForOne(t *testing.T) {
	svc, conn := newFakeService(t)
	svc.send(Event{Hello: &Hello{Phase: PhaseStarting}}, Event{Ask: true}, Event{Session: &Session{Leasing: true}})
	r := &recorder{}
	attach(t, conn, r, validToken())
	if req, ok := svc.next(); !ok || req.Op != OpToken || req.Token != validToken() {
		t.Errorf("request = %+v, want OpToken with the token", req)
	}
	if req, ok := svc.next(); ok {
		t.Errorf("then %+v, want the token handed over once", req)
	}
	if r.asked != 0 {
		t.Errorf("the person was asked %d times, though the token came with the command", r.asked)
	}
}

// A starting service that isn't asking drops a token, so it goes only once the session is up.
func TestAttachWithTokenSwitchesAStartingTunnelOnceItsSessionIsUp(t *testing.T) {
	svc, conn := newFakeService(t)
	svc.send(Event{Hello: &Hello{Phase: PhaseStarting}})
	done := make(chan *Remote)
	go func() { done <- attach(t, conn, &recorder{}, validToken()) }()
	if req, ok := svc.next(); ok {
		t.Fatalf("sent %+v while the service was starting", req)
	}
	svc.send(Event{Session: &Session{Leasing: true}})
	<-done
	if req, ok := svc.next(); !ok || req.Op != OpToken || req.Token != validToken() {
		t.Errorf("request = %+v, want OpToken with the token", req)
	}
}

func TestAttachWithTokenSaysWhyItCouldNotUseIt(t *testing.T) {
	cases := map[string]struct {
		session Session
		token   string
	}{
		"a .conf tunnel": {Session{Leasing: false}, validToken()},
		"a broken token": {Session{Leasing: true}, "dgv1_nada"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			svc, conn := newFakeService(t)
			svc.send(Event{Hello: &Hello{Phase: PhaseRunning}}, Event{Session: &c.session})
			rm := attach(t, conn, &recorder{}, c.token)
			if req, ok := svc.next(); ok {
				t.Errorf("sent %+v, want nothing", req)
			}
			if rm.TokenErr() == nil {
				t.Error("TokenErr is nil, want why the token was not used")
			}
		})
	}
}
