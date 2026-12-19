//go:build (linux && !android) || windows

package service

import (
	"errors"

	"github.com/bumaruf/discord-go-vpn/internal/profile"
)

var errNeedsAccount = errors.New("entre na sua conta para ligar o túnel do Discord")

// access is what a start leases Discord's tunnel with.
type access struct {
	Provision profile.Provisioning
	// Source is the profile opened along the way, or nil when the server didn't answer: the
	// supervisor keeps trying. The caller owns it.
	Source *profile.Source
}

// openAccess leases with the account the client lent, the only access the desktop v2 takes.
func openAccess(account profile.Provisioning) (access, error) {
	if !account.Configured() {
		return access{}, errNeedsAccount
	}
	source, err := profile.Open("", account)
	if why := profile.SessionRefusal(err); why != nil {
		return access{}, why
	}
	return access{Provision: account, Source: source}, nil
}
