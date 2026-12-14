//go:build !windows

package main

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
)

func TestSudoRoomsUpUsesTheInvokingUsersSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if err := apiclient.SaveSession(apiclient.Session{Server: "https://x", Token: "gvs_ana"}); err != nil {
		t.Fatal(err)
	}
	signedOutConfig(t) // root's own config, with no session

	asRoot = func() bool { return true }
	lookupHome = func(name string) (string, error) {
		if name != "ana" {
			return "", errors.New("unknown user")
		}
		return home, nil
	}
	t.Cleanup(func() { asRoot, lookupHome = defaultAsRoot, defaultLookupHome })

	t.Setenv("SUDO_USER", "ana")
	if sess, ok := invokingUserSession(); !ok || sess.Token != "gvs_ana" {
		t.Errorf("invokingUserSession = %+v, %v; want ana's session", sess, ok)
	}
	t.Setenv("SUDO_USER", "")
	if _, ok := invokingUserSession(); ok {
		t.Error("without sudo, found a session")
	}
}
