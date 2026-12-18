//go:build !windows

package servicemode

// StartStoppedService: only Windows has a service an update may leave stopped.
func StartStoppedService() error { return nil }
