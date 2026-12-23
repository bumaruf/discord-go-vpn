// Package apiclient talks to provisiond's /v2 routes: account login, rooms and
// the room connection. Unlike the v1 lease, the server has a domain with a
// publicly trusted certificate, so nothing is pinned.
package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultServer is the official build's server; release builds may set it with -ldflags -X.
var DefaultServer = "vpn-api.bumaruf.dev"

// DefaultPages is where DefaultServer's public pages live (the panel), such as
// the room links people share; set beside DefaultServer.
var DefaultPages = "https://vpn.bumaruf.dev"

// DefaultSite is where DefaultServer's share page lives; set beside DefaultServer. The page talks
// only to the server it was made for.
var DefaultSite = "https://shade.bumaruf.dev"

// SiteFor is where server's share page lives, known only for the default server.
func SiteFor(server string) string { return forDefault(server, DefaultSite) }

// PagesFor is where server's public pages live, known only for the default server.
func PagesFor(server string) string { return forDefault(server, DefaultPages) }

func forDefault(server, address string) string {
	if def, err := BaseURL(""); err == nil && server == def {
		return address
	}
	return ""
}

const (
	httpTimeout  = 20 * time.Second
	maxErrorBody = 512
	maxReplyBody = 1 << 20
)

type Client struct {
	// Server is a host, host:port or an https:// URL.
	Server string
	// Session is the account's gvs_ token; login routes go without it.
	Session string
	// HTTP nil means a client with a 20s timeout.
	HTTP *http.Client
}

// BaseURL turns what a person typed, or a govpn:// link carried, into the server's URL.
func BaseURL(server string) (string, error) {
	server = strings.TrimSpace(server)
	if server == "" {
		server = DefaultServer
	}
	if !strings.Contains(server, "://") {
		server = "https://" + server
	}
	u, err := url.Parse(server)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", fmt.Errorf("endereço de servidor inválido: %q", server)
	}
	// One spelling per server, so two of them compare as strings.
	host := strings.ToLower(u.Host)
	if u.Scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	}
	return strings.TrimRight(u.Scheme+"://"+host+u.Path, "/"), nil
}

// Host is what a person reads for a server BaseURL returned.
func Host(base string) string {
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		return u.Host
	}
	return base
}

// Error is a non-2xx answer; Message is the server's text, already in Portuguese.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("o servidor respondeu %d", e.Status)
}

func (e *Error) ReportCause() string { return fmt.Sprintf("http %d", e.Status) }

// IsSignedOut reports whether the session is no longer valid, so the person must log in again.
func IsSignedOut(err error) bool { return statusOf(err) == http.StatusUnauthorized }

// IsForbidden reports a 403: on the login routes, the account is suspended.
func IsForbidden(err error) bool { return statusOf(err) == http.StatusForbidden }

// IsNotFound reports a 404: on the room routes, the server has the rooms off.
func IsNotFound(err error) bool { return statusOf(err) == http.StatusNotFound }

// IsGone reports a 410: an expired room connection, invite, login request or login QR.
func IsGone(err error) bool { return statusOf(err) == http.StatusGone }

func statusOf(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: httpTimeout}
}

func (c *Client) request(ctx context.Context, method, path string, body any) (*http.Request, error) {
	base, err := BaseURL(c.Server)
	if err != nil {
		return nil, err
	}
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Session != "" {
		req.Header.Set("Authorization", "Bearer "+c.Session)
	}
	return req, nil
}

// do sends body as JSON and decodes a 2xx answer into out, when out isn't nil.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	req, err := c.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("não consegui falar com o servidor: %w", err)
	}
	defer resp.Body.Close()
	if err := checkStatus(resp); err != nil {
		return err
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxReplyBody)).Decode(out)
}

func checkStatus(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	reason, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	return &Error{Status: resp.StatusCode, Message: strings.TrimSpace(string(reason))}
}
