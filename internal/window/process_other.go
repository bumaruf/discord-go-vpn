//go:build !linux || android

package window

// NameProcess is Linux's: elsewhere nothing runs the window from memory.
func NameProcess() {}
