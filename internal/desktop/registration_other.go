//go:build !windows

package desktop

// platformRegistration: the Linux service restarts itself (systemd), so the app has none to
// restart.
func platformRegistration() registration { return nil }
