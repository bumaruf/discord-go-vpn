package apiclient

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "discord-go-vpn", "session.json"), nil
}

// LoadSession returns the saved session, if there is one.
func LoadSession() (Session, bool) {
	path, err := sessionPath()
	if err != nil {
		return Session{}, false
	}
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
