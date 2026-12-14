//go:build !windows

package main

import (
	"os"
	"os/user"
	"path/filepath"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
)

func canHoldInterface() bool { return os.Geteuid() == 0 }

// startStoppedService: only Windows has a service an update may leave stopped.
func startStoppedService() error { return nil }

var (
	defaultAsRoot     = func() bool { return os.Geteuid() == 0 }
	defaultLookupHome = func(name string) (string, error) {
		u, err := user.Lookup(name)
		if err != nil {
			return "", err
		}
		return u.HomeDir, nil
	}
	asRoot, lookupHome = defaultAsRoot, defaultLookupHome
)

// invokingUserSession finds the session of the person who ran sudo, which they saved in
// their own config folder (the default one: sudo doesn't pass on XDG_CONFIG_HOME).
func invokingUserSession() (apiclient.Session, bool) {
	name := os.Getenv("SUDO_USER")
	if name == "" || !asRoot() {
		return apiclient.Session{}, false
	}
	home, err := lookupHome(name)
	if err != nil {
		return apiclient.Session{}, false
	}
	return apiclient.LoadSessionIn(filepath.Join(home, ".config"))
}
