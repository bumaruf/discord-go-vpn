package apiclient

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

// Session is the logged-in account, saved in the person's own config folder:
// the app and the CLI run as the person, and hand only what the privileged
// service needs to it.
type Session struct {
	Server  string  `json:"server"`
	Token   string  `json:"token"`
	Account Account `json:"account"`
}

func (s Session) Client() *Client { return &Client{Server: s.Server, Session: s.Token} }

func sessionPath() (string, error) {
	return appdir.Path("session.json")
}

// LoadSession returns the saved session, if there is one.
func LoadSession() (Session, bool) {
	path, err := sessionPath()
	if err != nil {
		return Session{}, false
	}
	return loadSession(path)
}

// LoadSessionIn reads the session saved under another user's config folder.
func LoadSessionIn(configDir string) (Session, bool) {
	path := appdir.Find(configDir, "session.json")
	if path == "" {
		return Session{}, false
	}
	return loadSession(path)
}

func loadSession(path string) (Session, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Session{}, false
	}
	var s Session
	if json.Unmarshal(data, &s) != nil || s.Token == "" {
		return Session{}, false
	}
	return s, true
}

func SaveSession(s Session) error {
	path, err := sessionPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

func ForgetSession() {
	if path, err := sessionPath(); err == nil {
		_ = os.Remove(path)
	}
}

// DeviceName is the name this computer gets in the panel, in emails and in rooms.
func DeviceName() string {
	if name, err := os.Hostname(); err == nil {
		return name
	}
	return "PC"
}
