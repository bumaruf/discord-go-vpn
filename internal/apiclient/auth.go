package apiclient

import (
	"context"
	"errors"
	"time"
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

// LoginRequest carries InviteCode and Nickname only on signup.
type LoginRequest struct {
	Email      string `json:"email"`
	DeviceName string `json:"device_name"`
	InviteCode string `json:"invite_code,omitempty"`
	Nickname   string `json:"nickname,omitempty"`
}

type LoginResponse struct {
	RequestID  string `json:"request_id"`
	PollSecret string `json:"poll_secret"`
	// Code is the 4 digits the email shows too, so the person knows it's this login.
	Code      string `json:"code"`
	ExpiresAt string `json:"expires_at"`
}

type pollRequest struct {
	RequestID  string `json:"request_id"`
	PollSecret string `json:"poll_secret"`
}

type PollResponse struct {
	Status       string   `json:"status"`
	SessionToken string   `json:"session_token,omitempty"`
	Account      *Account `json:"account,omitempty"`
}

const statusApproved = "approved"

// session is the session an approved answer carries.
func (r PollResponse) session() (string, Account, bool) {
	if r.Status != statusApproved || r.SessionToken == "" || r.Account == nil {
		return "", Account{}, false
	}
	return r.SessionToken, *r.Account, true
}

// PollInterval is how often WaitApproval asks; the server expects about this pace.
const PollInterval = 2 * time.Second

func (c *Client) Login(ctx context.Context, req LoginRequest) (LoginResponse, error) {
	var out LoginResponse
	err := c.do(ctx, "POST", "/v2/auth/login", req, &out)
	return out, err
}

func (c *Client) Poll(ctx context.Context, login LoginResponse) (PollResponse, error) {
	var out PollResponse
	err := c.do(ctx, "POST", "/v2/auth/poll", pollRequest{RequestID: login.RequestID, PollSecret: login.PollSecret}, &out)
	return out, err
}

// WaitApproval polls until the email's button is pressed, returning the session
// and its account, or until the request expires (a 410) or ctx ends.
func (c *Client) WaitApproval(ctx context.Context, login LoginResponse) (string, Account, error) {
	tick := time.NewTicker(PollInterval)
	defer tick.Stop()
	for {
		res, err := c.Poll(ctx, login)
		if IsGone(err) {
			return "", Account{}, errors.New("o pedido de entrada expirou; peça um novo")
		}
		// Anything else, such as a dropped connection, is retried at the next tick.
		if token, account, ok := res.session(); err == nil && ok {
			return token, account, nil
		}
		select {
		case <-ctx.Done():
			return "", Account{}, ctx.Err()
		case <-tick.C:
		}
	}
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
