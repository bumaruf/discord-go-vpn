//go:build !linux || android

package main

import (
	"fmt"
	"os"
)

func runSystem([]string) int {
	fmt.Fprintln(os.Stderr, "o comando system só existe no Linux")
	return 2
}
