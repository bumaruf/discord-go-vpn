package appdir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMark(t *testing.T) {
	home := configHome(t)
	if Marked("seen") {
		t.Fatal("marked before Mark")
	}
	for range 2 {
		if err := Mark("seen"); err != nil {
			t.Fatal(err)
		}
	}
	if !Marked("seen") {
		t.Fatal("not marked after Mark")
	}
	info, err := os.Stat(filepath.Join(home, name))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("folder = %v, %v; want it private, as the token's", info, err)
	}
}

func TestMarkFailsWhereTheFolderCannotBeWritten(t *testing.T) {
	home := configHome(t)
	if err := os.WriteFile(filepath.Join(home, name), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Mark("seen"); err == nil {
		t.Fatal("no error with a file where the folder goes")
	}
	if Marked("seen") {
		t.Fatal("marked after failing")
	}
}
