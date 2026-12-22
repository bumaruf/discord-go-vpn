package apiclient

import (
	"context"
	"errors"
)

type Account struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Nickname string `json:"nickname"`
	Role     string `json:"role"`
}

// AccountUpdate is what the person changes in their own account.
type AccountUpdate struct {
	Nickname string `json:"nickname"`
}

// LoginRequest carries AccessKey only on signup.
type LoginRequest struct {
	Email      string `json:"email"`
	DeviceName string `json:"device_name"`
	AccessKey  string `json:"access_key,omitempty"`
	// TypedCode asks for an email with a code to type, not v1's button.
	TypedCode bool `json:"typed_code,omitempty"`
}

// LoginResponse has only AccessKeyRequired for an email without account.
type LoginResponse struct {
	RequestID         string `json:"request_id,omitempty"`
	PollSecret        string `json:"poll_secret,omitempty"`
	ExpiresAt         string `json:"expires_at,omitempty"`
	AccessKeyRequired bool   `json:"access_key_required,omitempty"`
}

type codeRequest struct {
	RequestID  string `json:"request_id"`
	PollSecret string `json:"poll_secret"`
	Code       string `json:"code"`
}

type invitePassRequest struct {
	Token string `json:"token"`
	Email string `json:"email"`
}

type invitePass struct {
	AccessKey string `json:"access_key"`
}

// SessionResponse answers a right code and a redeemed login QR.
type SessionResponse struct {
	Status       string   `json:"status"`
	SessionToken string   `json:"session_token,omitempty"`
	Account      *Account `json:"account,omitempty"`
}

const statusApproved = "approved"

func (r SessionResponse) session() (string, Account, error) {
	if r.Status != statusApproved || r.SessionToken == "" || r.Account == nil {
		return "", Account{}, errors.New("o servidor não devolveu a sessão")
	}
	return r.SessionToken, *r.Account, nil
}

func (c *Client) Login(ctx context.Context, req LoginRequest) (LoginResponse, error) {
	var out LoginResponse
	err := c.do(ctx, "POST", "/v2/auth/login", req, &out)
	return out, err
}

// EnterCode returns the session of a login. A wrong code is a 422, and a 410 when it was the
// last one the login takes, or the login is over.
func (c *Client) EnterCode(ctx context.Context, login LoginResponse, code string) (string, Account, error) {
	var out SessionResponse
	if err := c.do(ctx, "POST", "/v2/auth/code", codeRequest{RequestID: login.RequestID, PollSecret: login.PollSecret, Code: code}, &out); err != nil {
		return "", Account{}, err
	}
	return out.session()
}

// InvitePass trades a v1 invite for an access key only email signs up with. c must be the server
// of the token the invite came in.
func (c *Client) InvitePass(ctx context.Context, invite, email string) (string, error) {
	var out invitePass
	err := c.do(ctx, "POST", "/v2/auth/pass", invitePassRequest{Token: invite, Email: email}, &out)
	return out.AccessKey, err
}

func (c *Client) Me(ctx context.Context) (Account, error) {
	var out Account
	err := c.do(ctx, "GET", "/v2/me", nil, &out)
	return out, err
}

func (c *Client) UpdateAccount(ctx context.Context, req AccountUpdate) (Account, error) {
	var out Account
	err := c.do(ctx, "PATCH", "/v2/me", req, &out)
	return out, err
}

func (c *Client) Logout(ctx context.Context) error {
	return c.do(ctx, "POST", "/v2/auth/logout", struct{}{}, nil)
}
