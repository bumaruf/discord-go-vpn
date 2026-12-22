//go:build windows

package appdir

// inheritOwner has nothing to do: elevation keeps the person's account, or
// uses another one's own folder.
func inheritOwner(string) error { return nil }
