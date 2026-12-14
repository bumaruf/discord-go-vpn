package main

import (
	"io"
	"os"
	"path/filepath"
)

// installBinary copies the running binary into its own folder under Program Files, where the
// SYSTEM service runs it from (README → Windows), and returns the copy's path.
func installBinary(exe, programFiles string) (string, error) {
	dst := filepath.Join(programFiles, "Go VPN", "govpn.exe")
	if same, err := samePath(exe, dst); err != nil || same {
		return dst, err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	in, err := os.Open(exe)
	if err != nil {
		return "", err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), "govpn-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	// A running binary can't be replaced but can be moved aside, as update does.
	old := dst + ".old"
	_ = os.Remove(old)
	if err := os.Rename(dst, old); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		_ = os.Rename(old, dst)
		return "", err
	}
	_ = os.Remove(old)
	return dst, nil
}

func samePath(a, b string) (bool, error) {
	ia, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	ib, err := os.Stat(b)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return os.SameFile(ia, ib), nil
}
