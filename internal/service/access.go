//go:build (linux && !android) || windows

package service

import (
	"errors"

	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
)

var errNeedsAccount = errors.New("entre na sua conta para ligar o túnel do Discord")

// access is what a start leases Discord's tunnel with.
type access struct {
	Provision profile.Provisioning
	// Source is the profile opened along the way, or nil when the server didn't answer: the
	// supervisor keeps trying. The caller owns it.
	Source *profile.Source
	Origin string
}

// openAccess leases with the .conf, else the account, else the connection token saved here.
func openAccess(configPath string, account profile.Provisioning) (access, error) {
	if configPath != "" {
		source, err := profile.Open(configPath, profile.Provisioning{})
		if err != nil {
			return access{}, err
		}
		return access{Source: source, Origin: source.Origin}, nil
	}
	if !account.Configured() {
		return savedTokenAccess(errNeedsAccount)
	}
	source, err := profile.Open("", account)
	if why := profile.SessionRefusal(err); why != nil {
		return savedTokenAccess(why)
	}
	return access{Provision: account, Source: source, Origin: profile.LeaseOrigin}, nil
}

// savedTokenAccess leases with the connection token a v1 install saved here, an access of its
// own that the panel revokes apart. Without one that works, it fails with fallback, and nobody
// is asked for another.
func savedTokenAccess(fallback error) (access, error) {
	token, err := connectiontoken.Parse(connectiontoken.Saved())
	if err != nil {
		return access{}, fallback
	}
	res := access{Provision: token.Provisioning(), Origin: profile.LeaseOrigin}
	switch result, lease := connectiontoken.Validate(res.Provision); result {
	case connectiontoken.Refused:
		connectiontoken.Forget()
		return access{}, fallback
	case connectiontoken.Accepted:
		res.Source = lease
	}
	return res, nil
}
