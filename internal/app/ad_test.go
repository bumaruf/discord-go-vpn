package app

import (
	"runtime"
	"testing"
)

func TestTheAdOnlyShowsWhereV2Arrives(t *testing.T) {
	for platform, want := range map[[2]string]bool{
		{"linux", "amd64"}:   true,
		{"windows", "amd64"}: true,
		{"windows", "arm64"}: true,
		{"linux", "arm64"}:   false,
	} {
		if got := shadeShipsFor(platform[0], platform[1]); got != want {
			t.Errorf("shadeShipsFor%v = %v, want %v", platform, got, want)
		}
	}
}

func TestTheAdIsRememberedBetweenRuns(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("XDG_CONFIG_HOME steers the config folder only on Linux")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if (adMemory{}).Seen() {
		t.Fatal("seen before it played")
	}
	adMemory{}.Remember()
	if !(adMemory{}).Seen() {
		t.Error("forgotten on the next run")
	}
}
