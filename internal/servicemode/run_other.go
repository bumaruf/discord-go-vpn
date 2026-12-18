//go:build (!linux && !windows) || android

package servicemode

import (
	"fmt"
	"os"
)

func Run([]string) int {
	fmt.Fprintln(os.Stderr, "service: only on Linux")
	return 2
}
