//go:build !windows

package main

import "os"

func canHoldInterface() bool { return os.Geteuid() == 0 }
