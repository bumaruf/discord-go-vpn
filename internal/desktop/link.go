package desktop

import (
	"net/url"
	"strings"
)

// Scheme is what the panel's invite and room pages open the app with
// (panel/lib/app-links.ts): govpn://invite/<code> signs up and
// govpn://room/<code> joins a room, both with ?server= when the server isn't
// the default.
const Scheme = "govpn"

// Link kinds.
const (
	LinkSignup = "signup"
	LinkRoom   = "room"
)

type Link struct {
	Kind   string `json:"kind"`
	Code   string `json:"code"`
	Server string `json:"server,omitempty"`
}

// ParseLink reads a govpn:// link, or the page it came from (/i/<code> for an
// invite, /s/<code> for a room), so a pasted page link works too.
func ParseLink(raw string) (Link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return Link{}, false
	}
	var parts []string
	switch u.Scheme {
	case Scheme:
		parts = append([]string{u.Host}, strings.Split(strings.Trim(u.Path, "/"), "/")...)
	case "https":
		parts = strings.Split(strings.Trim(u.Path, "/"), "/")
	default:
		return Link{}, false
	}
	if len(parts) != 2 || parts[1] == "" {
		return Link{}, false
	}
	link := Link{Code: parts[1], Server: u.Query().Get("server")}
	switch parts[0] {
	case "invite", "i":
		link.Kind = LinkSignup
	case "room", "s":
		link.Kind = LinkRoom
	default:
		return Link{}, false
	}
	return link, true
}

// OpenLink shows a link the system handed the app, such as one clicked in a
// browser. It is kept until TakeLink, since one that opened the app arrives
// before the window listens.
func (a *App) OpenLink(raw string) bool {
	link, ok := ParseLink(raw)
	if ok {
		a.mu.Lock()
		a.link = &link
		a.mu.Unlock()
		a.emit.Emit(EventLink, link)
	}
	return ok
}

// TakeLink returns the link waiting to be shown, if any, and forgets it.
func (a *App) TakeLink() *Link {
	a.mu.Lock()
	defer a.mu.Unlock()
	link := a.link
	a.link = nil
	return link
}
