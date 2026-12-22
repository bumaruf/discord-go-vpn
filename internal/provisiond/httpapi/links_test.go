package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/links"
)

// linkServer is a server where ana has an account and a link.
type linkServer struct {
	*accountServer
	session, id string
}

func newLinkServer(t *testing.T) *linkServer {
	t.Helper()
	as := newAccountServer(t)
	as.links = links.New(as.clock.now)
	as.linkOffers = windowLimiter{max: linkOffersPerVisitor, window: linkOfferWindow}
	as.store.AddAccount(account.Account{Email: "ana@exemplo.com", Nickname: "ana"})
	ls := &linkServer{accountServer: as, session: as.sessionFor(t, "ana@exemplo.com")}
	rec := as.serve(as.authed(t, http.MethodPost, "/v2/links", ls.session, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("create = %d %q", rec.Code, rec.Body.String())
	}
	ls.id = decode[shareLinkJSON](t, rec.Body.Bytes()).ID
	return ls
}

// open sends an offer as a browser at addr does.
func (ls *linkServer) open(t *testing.T, addr, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	req := postRequest(t, "/v2/links/"+id+"/offer", body)
	req.RemoteAddr = addr
	return ls.serve(req)
}

// answerNext answers the next visit as the app.
func (ls *linkServer) answerNext(t *testing.T, answer linkAnswerRequest) {
	t.Helper()
	path := "/v2/links/" + ls.id
	rec := ls.serve(ls.authed(t, http.MethodGet, path+"/offer", ls.session, nil))
	if rec.Code != http.StatusOK {
		t.Errorf("next visit = %d %q", rec.Code, rec.Body.String())
		return
	}
	v := decode[linkVisitJSON](t, rec.Body.Bytes())
	if v.SDP != "offer" || v.MAC != "mac" {
		t.Errorf("the app was sent %+v", v)
	}
	if rec := ls.serve(ls.authed(t, http.MethodPost, path+"/visits/"+v.Visit+"/answer", ls.session, answer)); rec.Code != http.StatusNoContent {
		t.Errorf("answer = %d %q", rec.Code, rec.Body.String())
	}
}

var browserOffer = signedDescription{SDP: "offer", MAC: "mac"}

func TestABrowserWithoutAnAccountGetsTheAppsAnswer(t *testing.T) {
	for _, c := range []struct {
		answer linkAnswerRequest
		status int
	}{
		{linkAnswerRequest{SDP: "answer", MAC: "mac2"}, http.StatusOK},
		{linkAnswerRequest{Refused: refusedSecret}, http.StatusForbidden},
		{linkAnswerRequest{Refused: refusedBusy}, http.StatusLocked},
		{linkAnswerRequest{Refused: refusedFailed}, http.StatusBadGateway},
	} {
		ls := newLinkServer(t)
		answered := make(chan struct{})
		go func() {
			defer close(answered)
			ls.answerNext(t, c.answer)
		}()
		rec := ls.open(t, "1.1.1.1:5000", ls.id, browserOffer)
		<-answered
		if rec.Code != c.status || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Errorf("offer answered %+v = %d, any origin %q", c.answer, rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
		}
		if c.status == http.StatusOK {
			if got := decode[signedDescription](t, rec.Body.Bytes()); got != (signedDescription{SDP: "answer", MAC: "mac2"}) {
				t.Errorf("the browser was sent %+v", got)
			}
		}
	}
}

func TestLinkRoutesOfTheAppNeedItsAccount(t *testing.T) {
	ls := newLinkServer(t)
	ls.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	bia := ls.sessionFor(t, "bia@exemplo.com")
	answer := linkAnswerRequest{SDP: "answer", MAC: "mac"}
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodDelete, "/v2/links/" + ls.id, nil},
		{http.MethodGet, "/v2/links/" + ls.id + "/offer", nil},
		{http.MethodPost, "/v2/links/" + ls.id + "/visits/x/answer", answer},
	} {
		if rec := ls.serve(ls.authed(t, r.method, r.path, "", r.body)); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a session = %d", r.method, r.path, rec.Code)
		}
		if rec := ls.serve(ls.authed(t, r.method, r.path, bia, r.body)); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s from another account = %d", r.method, r.path, rec.Code)
		}
	}
}

func TestThePublicOfferIsBounded(t *testing.T) {
	t.Run("size", func(t *testing.T) {
		ls := newLinkServer(t)
		for name, body := range map[string]any{
			"too big":      signedDescription{SDP: strings.Repeat("x", maxLinkBody), MAC: "mac"},
			"a long MAC":   signedDescription{SDP: "offer", MAC: strings.Repeat("x", maxLinkMAC+1)},
			"nothing":      signedDescription{},
			"not an offer": []int{1},
		} {
			if rec := ls.open(t, "1.1.1.1:5000", ls.id, body); rec.Code != http.StatusBadRequest {
				t.Errorf("%s = %d", name, rec.Code)
			}
		}
	})
	t.Run("guessing links", func(t *testing.T) {
		ls := newLinkServer(t)
		ls.clock.advance(time.Minute) // the app is closed, so each offer is answered at once
		for range 10 * linkOffersPerVisitor {
			if rec := ls.open(t, "1.1.1.1:5000", "guess", []int{1}); rec.Code != http.StatusNotFound {
				t.Fatalf("unknown link = %d", rec.Code)
			}
		}
		if rec := ls.open(t, "1.1.1.1:5000", ls.id, browserOffer); rec.Code != http.StatusConflict {
			t.Errorf("the link, from the guesser's address = %d", rec.Code)
		}
	})
	t.Run("rate", func(t *testing.T) {
		ls := newLinkServer(t)
		ls.clock.advance(time.Minute) // the app is closed, so each offer is answered at once
		for range linkOffersPerVisitor {
			if rec := ls.open(t, "[2001:db8:1:2::1]:5000", ls.id, browserOffer); rec.Code != http.StatusConflict {
				t.Fatalf("offer to a closed app = %d", rec.Code)
			}
		}
		if rec := ls.open(t, "[2001:db8:1:2:ffff::9]:5000", ls.id, browserOffer); rec.Code != http.StatusTooManyRequests {
			t.Errorf("one more, from another address of the network = %d", rec.Code)
		}
		if rec := ls.open(t, "[2001:db8:1:3::1]:5000", ls.id, browserOffer); rec.Code != http.StatusConflict {
			t.Errorf("another network = %d", rec.Code)
		}
	})
}

func TestThePageMaySendJSONFromAnotherOrigin(t *testing.T) {
	ls := newLinkServer(t)
	req := httptest.NewRequest(http.MethodOptions, "/v2/links/"+ls.id+"/offer", nil)
	rec := ls.serve(req)
	h := rec.Header()
	if rec.Code != http.StatusNoContent || h.Get("Access-Control-Allow-Origin") != "*" ||
		h.Get("Access-Control-Allow-Methods") != "POST" || h.Get("Access-Control-Allow-Headers") != "Content-Type" {
		t.Errorf("preflight = %d %v", rec.Code, h)
	}
}

func TestLinkWireShapesMatchFixtures(t *testing.T) {
	contracttest.AssertRoundTrip[shareLinkJSON](t, "share-link.json")
	contracttest.AssertRoundTrip[linkVisitJSON](t, "share-link-visit.json")
	contracttest.AssertRoundTrip[signedDescription](t, "share-link-offer.json")
	contracttest.AssertRoundTrip[signedDescription](t, "share-link-answer.json")
	contracttest.AssertRoundTrip[linkAnswerRequest](t, "share-link-answer.json")
	contracttest.AssertRoundTrip[linkAnswerRequest](t, "share-link-refusal.json")
	if refusedFailed != apiclient.ShareRefusedFailed || refusedBusy != apiclient.ShareRefusedBusy || refusedSecret != apiclient.ShareRefusedSecret {
		t.Error("the app and the server name the refusals differently")
	}
}
