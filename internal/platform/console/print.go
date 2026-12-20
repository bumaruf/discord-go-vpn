package console

import (
	"fmt"
	"os"
)

func printResult(text string, failed bool) {
	out := os.Stdout
	if failed {
		out = os.Stderr
	}
	fmt.Fprintln(out, text)
}
