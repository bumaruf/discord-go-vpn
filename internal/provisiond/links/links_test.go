package links

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

var offer = Offer{SDP: "offer", MAC: "mac"}

func create(t *testing.T, s *Service, account string) Link {
	t.Helper()
	l, err := s.Create(account)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func wantErr(t *testing.T, what string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// open leaves an offer in the background and returns how it ended.
func open(s *Service, visitor, id string) <-chan error {
	ended := make(chan error, 1)
	go func() {
		_, err := s.Offer(context.Background(), visitor, id, offer)
		ended <- err
	}()
	return ended
}

func TestAnOfferReachesTheAppAndItsAnswerTheBrowser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(time.Now)
		l := create(t, s, "ana")
		go func() {
			v, ok, err := s.Next(t.Context(), "ana", l.ID)
			if err != nil || !ok || v.Offer != offer {
				t.Errorf("Next = %+v, %v, %v", v, ok, err)
			}
			wantErr(t, "answering for another account", s.Answer("bia", l.ID, v.ID, Answer{}), ErrNotFound)
			wantErr(t, "the answer", s.Answer("ana", l.ID, v.ID, Answer{SDP: "answer"}), nil)
			wantErr(t, "a second answer", s.Answer("ana", l.ID, v.ID, Answer{}), ErrNoVisit)
		}()
		synctest.Wait()
		a, err := s.Offer(t.Context(), "1.1.1.1", l.ID, offer)
		if err != nil || a.SDP != "answer" {
			t.Errorf("Offer = %+v, %v", a, err)
		}
	})
}

func TestTheLimitsPeopleAreToldHold(t *testing.T) {
	if TTL != 24*time.Hour {
		t.Errorf("a link lasts %s, not a day", TTL)
	}
	// cmd/provisiond cuts a request after 15s.
	if PollWait >= 15*time.Second || AnswerWait >= 15*time.Second {
		t.Errorf("the waits %s and %s outlast the server's timeouts", PollWait, AnswerWait)
	}
}

func TestNextGivesUpAfterAWhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(time.Now)
		l := create(t, s, "ana")
		start := time.Now()
		if _, ok, err := s.Next(t.Context(), "ana", l.ID); ok || err != nil || time.Since(start) != PollWait {
			t.Errorf("Next = %v, %v after %s", ok, err, time.Since(start))
		}
		_, _, err := s.Next(t.Context(), "bia", l.ID)
		wantErr(t, "another account's Next", err, ErrNotFound)
	})
}

func TestTheBrowserHearsThatTheAppIsOffline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(time.Now)
		l := create(t, s, "ana")
		start := time.Now()
		_, err := s.Offer(t.Context(), "1.1.1.1", l.ID, offer)
		wantErr(t, "an offer nobody took", err, ErrOffline)
		if took := time.Since(start); took != AnswerWait {
			t.Errorf("it took %s", took)
		}
		time.Sleep(offlineAfter)
		start = time.Now()
		_, err = s.Offer(t.Context(), "1.1.1.1", l.ID, offer)
		wantErr(t, "an offer with the app gone", err, ErrOffline)
		if took := time.Since(start); took != 0 {
			t.Errorf("it took %s, want an answer at once", took)
		}
	})
}

func TestALinkEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(time.Now)
		l := create(t, s, "ana")
		waiting := open(s, "1.1.1.1", l.ID)
		synctest.Wait()
		wantErr(t, "another account's Delete", s.Delete("bia", l.ID), ErrNotFound)
		wantErr(t, "Delete", s.Delete("ana", l.ID), nil)
		wantErr(t, "the browser waiting", <-waiting, ErrNotFound)

		l = create(t, s, "ana")
		time.Sleep(TTL)
		_, err := s.Offer(t.Context(), "1.1.1.1", l.ID, offer)
		wantErr(t, "an expired link", err, ErrNotFound)
	})
}

func TestAnAccountKeepsAFewLinks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(time.Now)
		first := create(t, s, "ana")
		time.Sleep(offlineAfter)
		for range MaxPerAccount - 1 {
			create(t, s, "ana")
		}
		// The app of the first is closed, so the next link takes its place.
		create(t, s, "ana")
		wantErr(t, "the replaced link", s.Delete("ana", first.ID), ErrNotFound)
		_, err := s.Create("ana")
		wantErr(t, "one more, all of them in use", err, ErrTooManyLinks)
		create(t, s, "bia")
	})
}

func TestAStrangerCantFillALink(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(time.Now)
		l := create(t, s, "ana")
		for range maxPerVisitor {
			open(s, "6.6.6.6", l.ID)
		}
		synctest.Wait()
		_, err := s.Offer(t.Context(), "6.6.6.6", l.ID, offer)
		wantErr(t, "one address with too many visits", err, ErrBusy)

		go func() {
			for range maxPerVisitor + 1 {
				v, _, _ := s.Next(t.Context(), "ana", l.ID)
				_ = s.Answer("ana", l.ID, v.ID, Answer{SDP: "answer"})
			}
		}()
		if _, err := s.Offer(t.Context(), "1.1.1.1", l.ID, offer); err != nil {
			t.Errorf("another visitor's offer = %v", err)
		}

		for i := range maxPerLink {
			open(s, fmt.Sprint(i), l.ID)
		}
		synctest.Wait()
		_, err = s.Offer(t.Context(), "2.2.2.2", l.ID, offer)
		wantErr(t, "a full link", err, ErrBusy)
		time.Sleep(AnswerWait)
	})
}

func TestTheOffersHeldAreBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(time.Now)
		for i := range maxWaiting / maxPerLink {
			l := create(t, s, fmt.Sprint(i))
			for visitor := range maxPerLink {
				open(s, fmt.Sprint(visitor), l.ID)
			}
		}
		synctest.Wait()
		l := create(t, s, "ana")
		_, err := s.Offer(t.Context(), "1.1.1.1", l.ID, offer)
		wantErr(t, "one more offer", err, ErrBusy)
		time.Sleep(AnswerWait)
		synctest.Wait()
		if s.waiting != 0 {
			t.Errorf("%d offers still held", s.waiting)
		}
	})
}

func TestABrowserThatLeavesFreesItsPlace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(time.Now)
		l := create(t, s, "ana")
		ctx, leave := context.WithCancel(t.Context())
		go func() { _, _ = s.Offer(ctx, "1.1.1.1", l.ID, offer) }()
		synctest.Wait()
		leave()
		synctest.Wait()
		if _, ok, _ := s.Next(t.Context(), "ana", l.ID); ok {
			t.Error("the app was sent a visit that had left")
		}
		if s.waiting != 0 {
			t.Errorf("%d offers still held", s.waiting)
		}
	})
}

func TestCloseEndsTheWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := New(time.Now)
		l := create(t, s, "ana")
		waiting := open(s, "1.1.1.1", l.ID)
		synctest.Wait()
		start := time.Now()
		s.Close()
		s.Close()
		wantErr(t, "the browser waiting", <-waiting, ErrOffline)
		if _, _, err := s.Next(t.Context(), "ana", l.ID); err != nil || time.Since(start) != 0 {
			t.Errorf("Next = %v after %s", err, time.Since(start))
		}
	})
}
