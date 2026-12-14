package control

import (
	"context"
	"errors"
	"testing"
	"time"
)

func fastRedial(t *testing.T) {
	t.Helper()
	wait, every := relaunchWait, redialEvery
	relaunchWait, redialEvery = time.Second, 5*time.Millisecond
	t.Cleanup(func() { relaunchWait, redialEvery = wait, every })
}

// dialer hands out the services in order, failing where one is nil, as while the service
// manager hasn't started the new one yet.
func dialer(conns ...*Conn) func() (*Conn, error) {
	return func() (*Conn, error) {
		if len(conns) == 0 {
			return nil, errors.New("no service")
		}
		c := conns[0]
		conns = conns[1:]
		if c == nil {
			return nil, errors.New("not up yet")
		}
		return c, nil
	}
}

func TestTheTokenReachesTheServiceAnUpdateRelaunched(t *testing.T) {
	fastRedial(t)
	old, oldConn := newFakeService(t)
	old.send(Event{Hello: &Hello{Phase: PhaseIdle}}, Event{Session: &Session{Restart: "v2.1.0"}})
	updated, updatedConn := newFakeService(t)
	updated.send(Event{Hello: &Hello{Phase: PhaseIdle}}, Event{Session: &Session{Leasing: true}})

	conn, _, sess, err := AttachKeepingToken(context.Background(), oldConn, dialer(nil, nil, updatedConn), &recorder{}, validToken())
	if err != nil {
		t.Fatal(err)
	}
	if conn != updatedConn || sess.Restart != "" || !sess.Leasing {
		t.Errorf("session %+v on the old connection: %v; want the updated service's", sess, conn == oldConn)
	}
	if req, ok := updated.next(); !ok || req.Op != OpConnect || req.Token != validToken() {
		t.Errorf("the updated service got %+v, want OpConnect with the token", req)
	}
}

func TestAnExitingServiceIsDialedAgain(t *testing.T) {
	fastRedial(t)
	old, oldConn := newFakeService(t)
	old.send(Event{Hello: &Hello{Phase: PhaseIdle}}, Event{Session: &Session{Restart: "v2.1.0"}})
	exiting, exitingConn := newFakeService(t)
	exiting.send(Event{Hello: &Hello{Phase: PhaseIdle}})
	go func() {
		_, _ = exiting.next()
		_ = exiting.conn.Close()
	}()
	updated, updatedConn := newFakeService(t)
	updated.send(Event{Hello: &Hello{Phase: PhaseIdle}}, Event{Session: &Session{Leasing: true}})

	conn, _, _, err := AttachKeepingToken(context.Background(), oldConn, dialer(exitingConn, updatedConn), &recorder{}, validToken())
	if err != nil || conn != updatedConn {
		t.Fatalf("err %v, on the updated service: %v", err, conn == updatedConn)
	}
	if req, ok := updated.next(); !ok || req.Token != validToken() {
		t.Errorf("the updated service got %+v, want the token", req)
	}
}

func TestWithoutATokenARelaunchIsLeftToTheCaller(t *testing.T) {
	fastRedial(t)
	svc, conn := newFakeService(t)
	svc.send(Event{Hello: &Hello{Phase: PhaseIdle}}, Event{Session: &Session{Restart: "v2.1.0"}})
	got, _, sess, err := AttachKeepingToken(context.Background(), conn, dialer(), &recorder{}, "")
	if err != nil || got != conn || sess.Restart != "v2.1.0" {
		t.Errorf("got %+v, %v; want the relaunch on the same connection", sess, err)
	}
}

func TestAServiceThatNeverComesBackIsAnError(t *testing.T) {
	fastRedial(t)
	svc, conn := newFakeService(t)
	svc.send(Event{Hello: &Hello{Phase: PhaseIdle}}, Event{Session: &Session{Restart: "v2.1.0"}})
	if _, _, _, err := AttachKeepingToken(context.Background(), conn, dialer(), &recorder{}, validToken()); err == nil {
		t.Error("no error, want one saying the service didn't come back")
	}
}

// The service may exit before the Restart event reaches the client, and a new connection may
// reach the exiting one before its Hello.
func TestADropBeforeTheRestartIsDialedAgain(t *testing.T) {
	fastRedial(t)
	old, oldConn := newFakeService(t)
	old.send(Event{Hello: &Hello{Phase: PhaseIdle}})
	go func() {
		_, _ = old.next()
		_ = old.conn.Close()
	}()
	mute, muteConn := newFakeService(t)
	_ = mute.conn.Close()
	updated, updatedConn := newFakeService(t)
	updated.send(Event{Hello: &Hello{Phase: PhaseIdle}}, Event{Session: &Session{Leasing: true}})

	conn, _, _, err := AttachKeepingToken(context.Background(), oldConn, dialer(muteConn, updatedConn), &recorder{}, validToken())
	if err != nil || conn != updatedConn {
		t.Fatalf("err %v, on the updated service: %v", err, conn == updatedConn)
	}
	if req, ok := updated.next(); !ok || req.Token != validToken() {
		t.Errorf("the updated service got %+v, want the token", req)
	}
}

func TestRelaunchesAreBounded(t *testing.T) {
	fastRedial(t)
	relaunching := func() *Conn {
		svc, conn := newFakeService(t)
		svc.send(Event{Hello: &Hello{Phase: PhaseIdle}}, Event{Session: &Session{Restart: "v2.1.0"}})
		return conn
	}
	conns := []*Conn{relaunching()}
	for range maxRelaunches {
		conns = append(conns, relaunching())
	}
	last := conns[len(conns)-1]
	conn, _, sess, err := AttachKeepingToken(context.Background(), conns[0], dialer(conns[1:]...), &recorder{}, validToken())
	if err != nil || sess.Restart == "" || conn != last {
		t.Errorf("got %+v, %v, on the last service: %v; want the last relaunch handed to the caller", sess, err, conn == last)
	}
}
