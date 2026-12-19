package apiclient

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

// LoginQR is a one-time code that logs another device into the account until ExpiresAt.
type LoginQR struct {
	Code      string `json:"code"`
	ExpiresAt string `json:"expires_at"`
}

type loginQRRedeem struct {
	Code       string `json:"code"`
	DeviceName string `json:"device_name"`
}

// CreateLoginQR asks for a login QR with the client's session.
func (c *Client) CreateLoginQR(ctx context.Context) (LoginQR, error) {
	var out LoginQR
	err := c.do(ctx, "POST", "/v2/auth/login-qr", struct{}{}, &out)
	return out, err
}

// RedeemLoginQR spends a login QR's code on a new session of its account; a used, expired or
// unknown code is a 410.
func (c *Client) RedeemLoginQR(ctx context.Context, code, deviceName string) (string, Account, error) {
	var out PollResponse
	if err := c.do(ctx, "POST", "/v2/auth/login-qr/redeem", loginQRRedeem{Code: code, DeviceName: deviceName}, &out); err != nil {
		return "", Account{}, err
	}
	token, account, ok := out.session()
	if !ok {
		return "", Account{}, errors.New("o servidor não devolveu a sessão")
	}
	return token, account, nil
}

// ParseLoginLink reads the link a login QR carries, shade://login?server=<host>&code=<code>;
// without server, it is the default one.
func ParseLoginLink(raw string) (server, code string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "shade" || u.Host != "login" || strings.Trim(u.Path, "/") != "" {
		return "", "", false
	}
	q := u.Query()
	code = q.Get("code")
	server, err = BaseURL(q.Get("server"))
	if code == "" || err != nil {
		return "", "", false
	}
	return server, code, true
}
