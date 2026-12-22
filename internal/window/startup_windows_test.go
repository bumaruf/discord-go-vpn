package window

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestAnEntryTurnedOffInTheTaskManagerIsOffUntilTurnedOnAgain(t *testing.T) {
	const id = "shade-startup-test"
	key, _, err := registry.CreateKey(registry.CURRENT_USER, startupApproved, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	t.Cleanup(func() { _ = key.DeleteValue(id) })

	for state, off := range map[byte]bool{2: false, 3: true} {
		if err := key.SetBinaryValue(id, []byte{state, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}); err != nil {
			t.Fatal(err)
		}
		if StartupTurnedOff(id) != off {
			t.Errorf("state %d: turned off = %v, want %v", state, !off, off)
		}
	}
	for range 2 {
		if err := ForgetStartupTurnedOff(id); err != nil {
			t.Fatal(err)
		}
		if StartupTurnedOff(id) {
			t.Error("still turned off")
		}
	}
}
