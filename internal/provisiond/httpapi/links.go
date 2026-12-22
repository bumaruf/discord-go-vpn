package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/netip"
	"slices"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/links"
)

const (
	// maxLinkBody and maxLinkMAC bound what a stranger can leave here; a browser's offer is under 4 KiB.
	maxLinkBody = 32 << 10
	maxLinkMAC  = 64

	linkOffersPerVisitor = 30
	linkOfferWindow      = time.Minute
)

// Why the app refuses a visit.
const (
	refusedSecret = "wrong_secret"
	refusedBusy   = "busy"
	refusedFailed = "failed"
)

type shareLinkJSON struct {
	ID        string `json:"id"`
	ExpiresAt string `json:"expires_at"`
}

// signedDescription is a WebRTC session description with its MAC, as each side sends its own.
type signedDescription struct {
	SDP string `json:"sdp"`
	MAC string `json:"mac"`
}

type linkVisitJSON struct {
	Visit string `json:"visit"`
	signedDescription
}

type linkAnswerRequest struct {
	SDP     string `json:"sdp,omitempty"`
	MAC     string `json:"mac,omitempty"`
	Refused string `json:"refused,omitempty"`
}

func accountID(r *http.Request) string { return identityFrom(r.Context()).Account.ID }

func (s *server) linkRoutes() map[string]http.Handler {
	session := func(h http.HandlerFunc) http.Handler { return s.requireSession(h) }
	return map[string]http.Handler{
		"POST /v2/links":                            session(s.handleCreateLink),
		"DELETE /v2/links/{id}":                     session(s.handleDeleteLink),
		"GET /v2/links/{id}/offer":                  session(s.handleNextVisit),
		"POST /v2/links/{id}/visits/{visit}/answer": session(s.handleAnswerVisit),
		"POST /v2/links/{id}/offer":                 anyOrigin(http.HandlerFunc(s.handleOffer)),
		"OPTIONS /v2/links/{id}/offer":              anyOrigin(http.HandlerFunc(linkPreflight)),
	}
}

// anyOrigin lets any page read the answer: the route takes no cookie and no session, and a preview
// of the site has an address of its own.
func anyOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		next.ServeHTTP(w, r)
	})
}

func linkPreflight(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Methods", http.MethodPost)
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleCreateLink(w http.ResponseWriter, r *http.Request) {
	l, err := s.links.Create(accountID(r))
	if s.linkFailed(w, err) {
		return
	}
	respond(w, shareLinkJSON{ID: l.ID, ExpiresAt: l.ExpiresAt.UTC().Format(time.RFC3339)})
}

func (s *server) handleDeleteLink(w http.ResponseWriter, r *http.Request) {
	if s.linkFailed(w, s.links.Delete(accountID(r), r.PathValue("id"))) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleNextVisit(w http.ResponseWriter, r *http.Request) {
	v, ok, err := s.links.Next(r.Context(), accountID(r), r.PathValue("id"))
	if s.linkFailed(w, err) {
		return
	}
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	respond(w, linkVisitJSON{Visit: v.ID, signedDescription: signedDescription{SDP: v.SDP, MAC: v.MAC}})
}

func (s *server) handleAnswerVisit(w http.ResponseWriter, r *http.Request) {
	var p linkAnswerRequest
	if !decodeRequestUpTo(maxLinkBody, w, r, &p) {
		return
	}
	valid := p.SDP != "" && p.MAC != "" && len(p.MAC) <= maxLinkMAC
	if p.Refused != "" {
		valid = slices.Contains([]string{refusedSecret, refusedBusy, refusedFailed}, p.Refused)
	}
	if !valid {
		http.Error(w, "pedido malformado", http.StatusBadRequest)
		return
	}
	err := s.links.Answer(accountID(r), r.PathValue("id"), r.PathValue("visit"), links.Answer(p))
	if s.linkFailed(w, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleOffer is the only route of a link that anyone reaches, with the id from the link and no
// account. It answers once the app does. Only who has a link gets past the first check, so a
// stranger costs one lookup and can't spend the limits of anyone, not even behind the same address.
func (s *server) handleOffer(w http.ResponseWriter, r *http.Request) {
	visitor := visitorNetwork(s.visitorAddr(r))
	id := r.PathValue("id")
	if !s.links.Known(id) {
		s.linkFailed(w, links.ErrNotFound)
		return
	}
	if !s.linkOffers.take(id+" "+visitor, s.now()) {
		http.Error(w, "tentativas demais; espere um minuto", http.StatusTooManyRequests)
		return
	}
	var p signedDescription
	if !decodeRequestUpTo(maxLinkBody, w, r, &p) {
		return
	}
	if p.SDP == "" || p.MAC == "" || len(p.MAC) > maxLinkMAC {
		http.Error(w, "pedido malformado", http.StatusBadRequest)
		return
	}
	a, err := s.links.Offer(r.Context(), visitor, id, links.Offer(p))
	if s.linkFailed(w, err) {
		return
	}
	switch a.Refused {
	case refusedSecret:
		http.Error(w, "o link está incompleto ou errado", http.StatusForbidden)
	case refusedBusy:
		http.Error(w, "outra pessoa está baixando por este link", http.StatusLocked)
	case refusedFailed:
		http.Error(w, "o app de quem enviou não conseguiu abrir a conexão", http.StatusBadGateway)
	default:
		respond(w, signedDescription{SDP: a.SDP, MAC: a.MAC})
	}
}

// visitorNetwork is what the limits of a link count: an IPv6 visitor has a whole /64 of addresses.
func visitorNetwork(addr string) string {
	ip, err := netip.ParseAddr(addr)
	if err != nil || ip.Unmap().Is4() {
		return addr
	}
	return netip.PrefixFrom(ip.WithZone(""), 64).Masked().String()
}

func (s *server) linkFailed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true // whoever asked is gone
	}
	status, message := http.StatusInternalServerError, "não consegui abrir o link agora; tente de novo"
	switch {
	case errors.Is(err, links.ErrNotFound):
		status, message = http.StatusNotFound, "este link não existe mais"
	case errors.Is(err, links.ErrOffline):
		status, message = http.StatusConflict, "quem enviou está offline"
	case errors.Is(err, links.ErrBusy):
		status, message = http.StatusServiceUnavailable, "gente demais abrindo este link agora; tente de novo em instantes"
	case errors.Is(err, links.ErrTooManyLinks):
		status, message = http.StatusTooManyRequests, "esta conta já tem links abertos demais em outros PCs; encerre um deles"
	case errors.Is(err, links.ErrNoVisit):
		status, message = http.StatusGone, "quem abriu o link já saiu"
	default:
		log.Printf("share links: %v", err)
	}
	http.Error(w, message, status)
	return true
}
