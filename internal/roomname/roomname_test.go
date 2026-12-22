package roomname

import "testing"

func TestOf(t *testing.T) {
	for nickname, want := range map[string]string{
		"Otávio":    "otavio.shade",
		"Bia Souza": "bia-souza.shade",
		" João_Pé ": "joao-pe.shade",
		"x--y":      "x-y.shade",
		"-42-":      "42.shade",
		"Rafa 🎮":    "rafa.shade",
		"!!":        "",
		"日本":        "",
		"água":     "agua.shade",
	} {
		if got := Of(nickname); got != want {
			t.Errorf("Of(%q) = %q, want %q", nickname, got, want)
		}
	}
}
