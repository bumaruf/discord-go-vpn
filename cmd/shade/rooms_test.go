package main

import (
	"errors"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/control"
)

func signedOutConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	t.Setenv("HOME", dir)
}

func TestRoomsCommandsThatNeedNoAccount(t *testing.T) {
	signedOutConfig(t)
	dialService = func() (*control.Conn, error) { return nil, errors.New("no service") }
	t.Cleanup(func() { dialService = control.Dial })

	for _, args := range [][]string{{"-h"}, {"--help"}, {"help"}, {"down"}, {"status"}} {
		if code := runRooms(args); code != 0 {
			t.Errorf("shade rooms %v signed out = %d, want 0", args, code)
		}
	}
	if code := runRooms([]string{"bogus"}); code != 2 {
		t.Errorf("shade rooms bogus = %d, want 2 (usage)", code)
	}
	if code := runRooms([]string{"list"}); code != 1 {
		t.Errorf("shade rooms list signed out = %d, want 1 (asks for a login)", code)
	}
}

func TestRoomNameWithSpaces(t *testing.T) {
	for _, tc := range []struct {
		args []string
		name string
		max  int
	}{
		{[]string{"Sexta", "do", "Valheim"}, "Sexta do Valheim", 0},
		{[]string{"Sexta", "do", "Valheim", "-max", "4"}, "Sexta do Valheim", 4},
		{[]string{"-max", "4", "Sexta", "do", "Valheim"}, "Sexta do Valheim", 4},
	} {
		name, max, err := parseCreateRoom(tc.args)
		if err != nil || name != tc.name || max != tc.max {
			t.Errorf("parseCreateRoom(%q) = %q, %d, %v; want %q, %d", tc.args, name, max, err, tc.name, tc.max)
		}
	}
	for _, args := range [][]string{nil, {"-max"}, {"Sexta", "-max"}, {"-max", "4"}} {
		if name, _, err := parseCreateRoom(args); err == nil {
			t.Errorf("parseCreateRoom(%q) = %q, want an error", args, name)
		}
	}
}
