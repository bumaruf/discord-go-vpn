package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"slices"

	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

const settingsFile = "app.json"

// Settings are this PC's choices, saved beside the session.
type Settings struct {
	// AutoDiscord is how the account signed in here left Discord's tunnel.
	AutoDiscord bool `json:"auto_discord"`
	// DiscordByAccount is AutoDiscord for every account that signed in here, by account id.
	DiscordByAccount map[string]bool `json:"discord_by_account,omitempty"`
	// RoomsOff lists the ids of the rooms turned off, by account id.
	RoomsOff map[string][]string `json:"rooms_off,omitempty"`
	// AutostartSet says the app already turned its start at login on once;
	// from then on it is the person's to change.
	AutostartSet bool `json:"autostart_set"`
}

func (s *Settings) leaveDiscord(account string, on bool) {
	s.AutoDiscord = on
	if s.DiscordByAccount == nil {
		s.DiscordByAccount = map[string]bool{}
	}
	s.DiscordByAccount[account] = on
}

func (s *Settings) switchRoom(account, id string, on bool) {
	off := slices.DeleteFunc(slices.Clone(s.RoomsOff[account]), func(o string) bool { return o == id })
	if !on {
		off = append(off, id)
	}
	s.setRoomsOff(account, off)
}

func (s *Settings) setRoomsOff(account string, ids []string) {
	if len(ids) == 0 {
		delete(s.RoomsOff, account)
		return
	}
	if s.RoomsOff == nil {
		s.RoomsOff = map[string][]string{}
	}
	s.RoomsOff[account] = ids
}

func loadSettings() Settings {
	var s Settings
	if path, err := appdir.Path(settingsFile); err == nil {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &s)
		}
	}
	return s
}

// changeSettings applies change, which runs with mu held, and saves the result. A change that
// couldn't be saved still holds until the app closes.
func (a *App) changeSettings(change func(*Settings)) error {
	a.savingSettings.Lock()
	defer a.savingSettings.Unlock()
	a.mu.Lock()
	change(&a.settings)
	data, err := json.MarshalIndent(a.settings, "", "  ")
	a.mu.Unlock()
	if err == nil {
		// Cut short, it would read as every room turned on.
		err = appdir.WriteFile(settingsFile, data)
	}
	if err != nil {
		return errors.New("não consegui guardar a escolha: " + errtext.Translate(err))
	}
	return nil
}

func (a *App) AutostartSet() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings.AutostartSet
}

func (a *App) MarkAutostartSet() error {
	return a.changeSettings(func(s *Settings) { s.AutostartSet = true })
}
