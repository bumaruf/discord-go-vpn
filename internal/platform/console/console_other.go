//go:build !windows

package console

import (
	"fmt"
	"os"
)

// Only wiresock mode elevates; on Linux the netns error asks for sudo instead.
func IsElevated() bool { return false }
func Elevate() bool    { return false }
func HoldWindow()      {}

func Report(text string, failed bool) {
	if failed {
		fmt.Fprintln(os.Stderr, text)
		return
	}
	fmt.Println(text)
}
