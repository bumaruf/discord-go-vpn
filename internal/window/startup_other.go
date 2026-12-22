//go:build !windows

package window

func StartupTurnedOff(string) bool { return false }

func ForgetStartupTurnedOff(string) error { return nil }
