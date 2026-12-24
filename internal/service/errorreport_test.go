//go:build linux && !android

package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport/errorreporttest"
	"github.com/bumaruf/discord-go-vpn/internal/roomsupervisor"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

func newReports(t *testing.T) (*errorreporttest.Sentry, *errorreport.Reporter) {
	t.Helper()
	sentry := errorreporttest.New()
	t.Cleanup(sentry.Close)
	return sentry, errorreport.New(errorreport.Options{DSN: sentry.DSN(), Release: "v2.1.0", Dir: t.TempDir(), Choice: errorreport.SavedChoice})
}

func choose(t *testing.T, conn *control.Conn, choice errorreport.Choice) control.ErrorReports {
	t.Helper()
	if err := conn.Send(control.Request{Op: control.OpErrorReports, ErrorReports: choice}); err != nil {
		t.Fatal(err)
	}
	return *nextEvent(t, conn, "the choice saved", func(e control.Event) bool { return e.ErrorReports != nil }).ErrorReports
}

func TestTheServiceKeepsTheChoiceAboutErrorReports(t *testing.T) {
	_, reports := newReports(t)
	socket := serve(t, Options{Reports: reports})
	greeted := func() errorreport.Choice {
		return nextEvent(t, dialWhenUp(t, socket), "its hello", func(e control.Event) bool { return e.Hello != nil }).Hello.ErrorReports
	}
	if got := greeted(); got != errorreport.NotTold {
		t.Errorf("a computer where nobody was told says %q", got)
	}
	app := dialWhenUp(t, socket)
	for _, choice := range []errorreport.Choice{errorreport.On, errorreport.Off} {
		if got := choose(t, app, choice); got.Choice != choice || got.Error != "" {
			t.Errorf("choosing %s answered %+v", choice, got)
		}
		if got := greeted(); got != choice {
			t.Errorf("the next client is told %q, want %q", got, choice)
		}
	}
}

// The window then shows neither the notice nor the switch.
func TestABuildThatReportsNothingSaysNothing(t *testing.T) {
	socket := serve(t, Options{})
	hello := nextEvent(t, dialWhenUp(t, socket), "its hello", func(e control.Event) bool { return e.Hello != nil }).Hello
	if hello.ErrorReports != "" {
		t.Errorf("the hello says %q", hello.ErrorReports)
	}
}

func TestReportsCarryTheAccountTheServiceBorrowed(t *testing.T) {
	sentry, reports := newReports(t)
	socket := serve(t, Options{Reports: reports})
	app := dialWhenUp(t, socket)
	choose(t, app, errorreport.On)
	account := leasingAccount(t)
	account.Account = "65f1a2b3c4d5e6f7a8b9c0d1"
	connect(t, app, control.Request{Op: control.OpConnect, Account: account})
	reports.Report(errorreport.RoomsDown, "open", errors.New("x"))
	reports.Flush(t.Context())
	got := sentry.Wait("rooms_down", 1, 2*time.Second)
	if len(got) != 1 || got[0].Event.User["id"] != account.Account {
		t.Errorf("received %+v, want the account's id", got)
	}
}

// After a sign-out the service holds nobody's session, so its errors are nobody's.
func TestReportsForgetTheAccountOnceNothingRunsWithIt(t *testing.T) {
	sentry, reports := newReports(t)
	socket := serve(t, Options{Reports: reports, OpenRooms: func() (roomsupervisor.Interface, error) { return nil, errors.New("x") }, RoomsAPI: func(string, string) roomsupervisor.API { return &roomsAPI{} }})
	app := dialWhenUp(t, socket)
	choose(t, app, errorreport.On)
	seen := 0
	account := func() string {
		seen++
		reports.Report(errorreport.UpdateFailing, fmt.Sprintf("step%d", seen), errors.New("x"))
		reports.Flush(t.Context())
		got := sentry.Wait("update_failing", seen, 2*time.Second)
		return got[len(got)-1].Event.User["id"]
	}
	if err := app.Send(control.Request{Op: control.OpRoomsUp, Rooms: &control.AccountSession{Server: "x", Session: "gvs_a", Account: "conta-a"}}); err != nil {
		t.Fatal(err)
	}
	nextEvent(t, app, "the rooms starting", func(e control.Event) bool { return e.Rooms != nil })
	if got := account(); got != "conta-a" {
		t.Errorf("with the rooms up the report names %q", got)
	}
	if err := app.Send(control.Request{Op: control.OpRoomsDown}); err != nil {
		t.Fatal(err)
	}
	choose(t, app, errorreport.On) // answered after the rooms came down
	if got := account(); got != "" {
		t.Errorf("after them the report still names %q", got)
	}
}

func TestUpdatesThatKeepFailingAreReported(t *testing.T) {
	online := func(failures int) []string {
		var got []string
		synctest.Test(t, func(t *testing.T) {
			s := newService(context.Background(), Options{Updates: &releases{err: errors.New("x")}}, nil)
			s.reportUpdate = func(step string, _ error) { got = append(got, step) }
			for range failures {
				s.mu.Lock()
				s.lookForUpdate()
				l := s.updates.look
				s.mu.Unlock()
				<-l.done
			}
		})
		return got
	}
	if got := online(4); len(got) != 0 {
		t.Errorf("reported %v after four failures", got)
	}
	if got := online(5); len(got) != 1 || got[0] != "download" {
		t.Errorf("reported %v after five failures, want the download", got)
	}
}

var _ Updates = (*update.Updater)(nil)
