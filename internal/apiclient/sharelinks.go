package apiclient

import (
	"context"
	"net/url"
)

// Why the sender refuses a visit, as the server names it.
const (
	// ShareRefusedSecret: the offer wasn't signed with the link's secret.
	ShareRefusedSecret = "wrong_secret"
	// ShareRefusedBusy: someone is downloading through the link.
	ShareRefusedBusy = "busy"
	// ShareRefusedFailed: the app could not take the offer.
	ShareRefusedFailed = "failed"
)

// ShareLink is a link that sends one file to a browser.
type ShareLink struct {
	ID        string `json:"id"`
	ExpiresAt string `json:"expires_at"`
}

// ShareVisit is a browser that opened the link: its WebRTC offer and the offer's MAC.
type ShareVisit struct {
	Visit string `json:"visit"`
	SDP   string `json:"sdp"`
	MAC   string `json:"mac"`
}

// ShareAnswer has either Refused or the other two.
type ShareAnswer struct {
	SDP     string `json:"sdp,omitempty"`
	MAC     string `json:"mac,omitempty"`
	Refused string `json:"refused,omitempty"`
}

func shareLinkPath(id string) string { return "/v2/links/" + url.PathEscape(id) }

func (c *Client) CreateShareLink(ctx context.Context) (ShareLink, error) {
	var out ShareLink
	err := c.do(ctx, "POST", "/v2/links", nil, &out)
	return out, err
}

func (c *Client) DeleteShareLink(ctx context.Context, id string) error {
	return c.do(ctx, "DELETE", shareLinkPath(id), nil, nil)
}

// NextShareVisit waits a few seconds for someone to open the link; false when nobody did.
func (c *Client) NextShareVisit(ctx context.Context, id string) (ShareVisit, bool, error) {
	var out ShareVisit
	err := c.do(ctx, "GET", shareLinkPath(id)+"/offer", nil, &out)
	return out, err == nil && out.Visit != "", err
}

func (c *Client) AnswerShareVisit(ctx context.Context, id, visit string, answer ShareAnswer) error {
	return c.do(ctx, "POST", shareLinkPath(id)+"/visits/"+url.PathEscape(visit)+"/answer", answer, nil)
}
