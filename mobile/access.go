//go:build linux

package mobile

import (
	"os"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

const errNoAccess = message("Entre na sua conta pelo app.")

// HasAccess reports whether Connect has something to connect with. It reads only local files.
// conf is the imported .conf's path, empty without one.
func HasAccess(conf string) bool {
	_, signedIn := apiclient.LoadSession()
	return conf != "" || signedIn
}

// Connect starts Discord's tunnel with the .conf or, without one, the account. It blocks on the
// network, so the app calls it off the main thread.
func Connect(conf, label string, host Host) (*Session, error) {
	if !HasAccess(conf) {
		if why := LastRefusal(); why != "" {
			return nil, message(why)
		}
		return nil, errNoAccess
	}
	clearRefusal()
	if conf != "" {
		return connectFile(conf, host)
	}
	return connectAccount(label, host)
}

// refusalFile keeps why the last access was forgotten: Android may kill the app before the
// person opens it.
const refusalFile = "refusal"

// LastRefusal is why the server refused the access this phone had. A sign-in or a
// start with another access clears it.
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
