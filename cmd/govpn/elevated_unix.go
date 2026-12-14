//go:build !windows

package main

import "os"

func canHoldInterface() bool { return os.Geteuid() == 0 }

// startStoppedService: only Windows has a service an update may leave stopped.
func startStoppedService() bool { return false }
