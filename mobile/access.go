//go:build linux

package mobile

import (
	"os"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

const errNoAccess = message("Entre na sua conta ou cole o token de conexão no app.")

type access int

const (
	accessNone access = iota
	accessFile
	accessToken
	accessAccount
)

// chooseAccess is what a start leases with: the .conf, a token just typed, the account, the
// saved token, in this order.
func chooseAccess(conf, typed string) access {
	if conf != "" {
		return accessFile
	}
	if typed != "" {
		return accessToken
	}
	if _, ok := apiclient.LoadSession(); ok {
		return accessAccount
	}
	if SavedToken() != "" {
		return accessToken
	}
	return accessNone
}

// HasAccess reports whether Connect has something to connect with, nothing being typed. It
// reads only local files. conf is the imported .conf's path, empty without one.
func HasAccess(conf string) bool { return chooseAccess(conf, "") != accessNone }

// Connect starts Discord's tunnel with the access chooseAccess picks; typed is empty unless
// the person just pasted a token. It blocks on the network, so the app calls it off the main
// thread.
func Connect(conf, typed, label string, host Host) (*Session, error) {
	chosen := chooseAccess(conf, typed)
	if chosen == accessNone {
		if why := LastRefusal(); why != "" {
			return nil, message(why)
		}
		return nil, errNoAccess
	}
	clearRefusal()
	switch chosen {
	case accessFile:
		return connectFile(conf, host)
	case accessAccount:
		return connectAccount(label, host)
	default:
		if typed == "" {
			typed = SavedToken()
		}
		return connectToken(typed, label, host)
	}
}

// refusalFile keeps why the last access was forgotten: Android may kill the app before the
// person opens it.
const refusalFile = "refusal"

// LastRefusal is why the server refused the access this phone had. A sign-in, a start with
// another access or ForgetToken clears it.
func LastRefusal() string {
	path, err := appdir.Path(refusalFile)
	if err != nil {
		return ""
	}
	why, _ := os.ReadFile(path)
	return string(why)
}

func saveRefusal(why string) { _ = appdir.WriteFile(refusalFile, []byte(why)) }

func clearRefusal() {
	if path, err := appdir.Path(refusalFile); err == nil {
		_ = os.Remove(path)
	}
}
