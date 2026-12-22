//go:build !windows

package appdir

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A run with sudo that kept the person's HOME creates files in their folder.
func TestMarkByRootGivesWhatItCreatesToTheFoldersOwner(t *testing.T) {
	home := configHome(t)
	config := filepath.Join(home, ".config")
	t.Setenv("XDG_CONFIG_HOME", config)

	type change struct {
		path     string
		uid, gid int
	}
	var got []change
	realRoot, realChown := isRoot, chown
	t.Cleanup(func() { isRoot, chown = realRoot, realChown })
	isRoot = true
	chown = func(path string, uid, gid int) error {
		got = append(got, change{path, uid, gid})
		return nil
	}

	if err := Mark("seen"); err != nil {
		t.Fatal(err)
	}
	uid, gid := os.Getuid(), os.Getgid()
	want := []change{
		{config, uid, gid},
		{filepath.Join(config, name), uid, gid},
		{filepath.Join(config, name, "seen"), uid, gid},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("chown calls = %v, want %v", got, want)
	}

	got = nil
	if err := Mark("seen"); err != nil || got != nil {
		t.Errorf("a second Mark changed %v, %v; want nothing touched", got, err)
	}
}
