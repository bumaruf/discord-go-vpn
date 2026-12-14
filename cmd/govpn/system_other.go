//go:build !linux || android

package main

import (
	"fmt"
	"os"
)

func runSystem([]string) int {
	fmt.Fprintln(os.Stderr, "system: only on Linux")
	return 2
}
