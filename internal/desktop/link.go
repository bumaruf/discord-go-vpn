package desktop

import (
	"net/url"
	"slices"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
)

// Schemes are the app's link schemes: shade://invite/<code> signs up and
// shade://room/<code> joins a room, both with ?server= when the server isn't
// the default. The panel's invite and room pages still open govpn://
// (panel/lib/app-links.ts), the only one apps from before the rename know
// (docs/legacy.md).
var Schemes = []string{"shade", "govpn"}

// IsAppLink reports whether raw is a link in one of the app's own schemes.
func IsAppLink(raw string) bool {
	for _, s := range Schemes {
		if strings.HasPrefix(raw, s+"://") {
			return true
		}
	}
	return false
}

// Link kinds.
const (
	LinkSignup = "signup"
	LinkRoom   = "room"
)

type Link struct {
	Kind string `json:"kind"`
	Code string `json:"code"`
	// Server is set for every room link, the default one included, so the window compares it
	// with State.Server as strings.
	Server     string `json:"server,omitempty"`
	ServerHost string `json:"server_host,omitempty"`
}

// ParseLink reads a link in one of Schemes, or the page it came from (/i/<code> for an
// invite, /s/<code> for a room), so a pasted page link works too.
func ParseLink(raw string) (Link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return Link{}, false
	}
	var parts []string
	switch {
	case slices.Contains(Schemes, u.Scheme):
		parts = append([]string{u.Host}, strings.Split(strings.Trim(u.Path, "/"), "/")...)
	case u.Scheme == "https":
		parts = strings.Split(strings.Trim(u.Path, "/"), "/")
	default:
		return Link{}, false
	}
	if len(parts) != 2 || parts[1] == "" {
		return Link{}, false
	}
	link := Link{Code: parts[1]}
	server := u.Query().Get("server")
	switch parts[0] {
	case "invite", "i":
		link.Kind = LinkSignup
	case "room", "s":
		link.Kind = LinkRoom
	default:
		return Link{}, false
	}
	if server != "" || link.Kind == LinkRoom {
		if link.Server, err = apiclient.BaseURL(server); err != nil {
			return Link{}, false
		}
		link.ServerHost = apiclient.Host(link.Server)
	}
	return link, true
}

// FindLink reads a link pasted alone or inside text, such as the invitation the app copies
// with a room's link at its end; the last link in the text wins.
func FindLink(text string) (Link, bool) {
	fields := strings.Fields(text)
	for i := len(fields) - 1; i >= 0; i-- {
		if link, ok := ParseLink(strings.Trim(fields[i], `"'<>.,;:()`)); ok {
			return link, true
		}
	}
	return Link{}, false
}

// OpenLink shows a link the system handed the app, such as one clicked in a
// browser. It is kept until TakeLink, since one that opened the app arrives
// before the window listens.
func (a *App) OpenLink(raw string) bool {
	link, ok := FindLink(raw)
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
