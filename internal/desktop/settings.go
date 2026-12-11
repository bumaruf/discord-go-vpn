package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

// Settings are this PC's choices, saved beside the session.
type Settings struct {
	// AutoDiscord connects Discord's tunnel when the app opens, as the tray always did.
	AutoDiscord bool `json:"auto_discord"`
	// AutostartSet says the app already turned its start at login on once;
	// from then on it is the person's to change.
	AutostartSet bool `json:"autostart_set"`
}

func defaultSettings() Settings { return Settings{AutoDiscord: true} }

func loadSettings() Settings {
	s := defaultSettings()
	if path, err := appdir.Path("app.json"); err == nil {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &s)
		}
	}
	return s
}

func (a *App) Settings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

func (a *App) SaveSettings(s Settings) error {
	path, err := appdir.Path("app.json")
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	a.mu.Lock()
	a.settings = s
	a.mu.Unlock()
	return nil
}
