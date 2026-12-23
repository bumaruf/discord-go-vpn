package account

import (
	"context"
	"errors"
	"time"
)

// LoginQRTTL is how long a login QR the PC shows stays valid.
const LoginQRTTL = 2 * time.Minute

// ErrLoginQRGone covers an unknown, expired or already used login QR, without telling which.
var ErrLoginQRGone = errors.New("login QR gone")

// LoginQR is what the store keeps of a login QR: never the code, only its hash.
type LoginQR struct {
	CodeHash  string
	AccountID string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type CreatedLoginQR struct {
	Code      string
	ExpiresAt time.Time
}

// CreateLoginQR issues a one-time code that logs another device into the account.
func (s *Service) CreateLoginQR(ctx context.Context, accountID string) (CreatedLoginQR, error) {
	code, err := s.secret(secretBytes)
	if err != nil {
		return CreatedLoginQR{}, err
	}
	now := s.now()
	q := LoginQR{CodeHash: Hash(code), AccountID: accountID, CreatedAt: now, ExpiresAt: now.Add(LoginQRTTL)}
	if err := s.store.InsertLoginQR(ctx, q); err != nil {
		return CreatedLoginQR{}, err
	}
	return CreatedLoginQR{Code: code, ExpiresAt: q.ExpiresAt}, nil
}

// RedeemLoginQR spends the code on a new session of its account, independent of the one that
// created it.
func (s *Service) RedeemLoginQR(ctx context.Context, code, deviceName string) (NewSession, error) {
	if code == "" {
		return NewSession{}, ErrLoginQRGone
	}
	q, err := s.store.TakeLoginQR(ctx, Hash(code), s.now())
	if err != nil {
		return NewSession{}, err
	}
	if q == nil {
		return NewSession{}, ErrLoginQRGone
	}
	a, err := s.store.FindAccount(ctx, q.AccountID)
	if err != nil {
		return NewSession{}, err
	}
	if a == nil {
		return NewSession{}, ErrLoginQRGone
	}
	if a.Status == StatusSuspended {
		return NewSession{}, ErrSuspended
	}
	return s.newSession(ctx, *a, deviceName)
}
