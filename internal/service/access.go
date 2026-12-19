//go:build (linux && !android) || windows

package service

import (
	"errors"

	"github.com/bumaruf/discord-go-vpn/internal/profile"
)

var errNeedsAccount = errors.New("entre na sua conta para ligar o túnel do Discord")

// openAccess leases with the account the client lent, the only access the desktop v2 takes. The
// source is nil when the server didn't answer: the supervisor keeps trying. The caller owns it.
func openAccess(account profile.Provisioning) (*profile.Source, error) {
	if !account.Configured() {
		return nil, errNeedsAccount
	}
	source, err := profile.Open("", account)
	if why := profile.SessionRefusal(err); why != nil {
		return nil, why
	}
	return source, nil
}
