package window

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// startupApproved is where the Task Manager and the Settings app keep the startup entries
// turned off there, which stay in the Run key.
const startupApproved = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`

// StartupTurnedOff says the person turned the Run entry named id off in Windows' own settings.
func StartupTurnedOff(id string) bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, startupApproved, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	state, _, err := key.GetBinaryValue(id)
	return err == nil && len(state) > 0 && state[0]&1 == 1
}

// ForgetStartupTurnedOff lets the Run entry named id start again.
func ForgetStartupTurnedOff(id string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, startupApproved, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(id); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
