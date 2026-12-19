//go:build !linux || !amd64 || android

package embedded

// Window returns nil: only the Linux amd64 shade carries a window, the
// platform the window's release is built for.
func Window() []byte { return nil }
