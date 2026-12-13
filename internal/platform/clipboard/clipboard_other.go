//go:build !windows

package clipboard

// Text is only needed on Windows: other terminals deliver a paste to the program themselves.
func Text() string { return "" }
