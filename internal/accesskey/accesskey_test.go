package accesskey

import (
	"crypto/rand"
	"os"
	"regexp"
	"strings"
	"testing"
)

func newKey(t *testing.T) string {
	t.Helper()
	key, err := New(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestANewKeyParses(t *testing.T) {
	shape := regexp.MustCompile(`^SHADE(-[A-HJKMNP-Z2-9]{4}){3}$`)
	for range 200 {
		key := newKey(t)
		if !shape.MatchString(key) {
			t.Fatalf("key = %q", key)
		}
		if got, ok := Parse(key); !ok || got != key {
			t.Fatalf("Parse(%q) = %q, %v", key, got, ok)
		}
	}
}

func TestParseTakesAKeyAsPeoplePasteIt(t *testing.T) {
	key := newKey(t)
	bare := strings.TrimPrefix(key, Prefix)
	for name, text := range map[string]string{
		"spaces around": "  " + key + "\n",
		"lower case":    strings.ToLower(key),
		"no hyphens":    strings.ReplaceAll(key, "-", ""),
		"spaces":        strings.ReplaceAll(key, "-", " "),
		"no prefix":     bare,
		"the message":   "O Shade abre o Discord. Baixe em https://shade.bumaruf.dev e use a chave no Shade:\n\n" + key + ".\n",
	} {
		if got, ok := Parse(text); !ok || got != key {
			t.Errorf("%s: Parse(%q) = %q, %v; want %q", name, text, got, ok, key)
		}
	}
}

// The message the panel copies is often pasted whole.
func TestParseFindsTheKeyInThePanelsMessage(t *testing.T) {
	source, err := os.ReadFile("../../panel/app/dashboard/invites/access-key-texts.ts")
	if err != nil {
		t.Fatal(err)
	}
	_, message, found := strings.Cut(string(source), "accessKeyMessage(key: string): string {")
	if !found || !strings.Contains(message, "${key}") {
		t.Fatal("no accessKeyMessage with a key in the panel")
	}
	key := newKey(t)
	if got, ok := Parse(strings.ReplaceAll(message, "${key}", key)); !ok || got != key {
		t.Errorf("Parse = %q, %v; want %q", got, ok, key)
	}
}

func TestParseCatchesTypos(t *testing.T) {
	key := newKey(t)
	for i := len(Prefix); i < len(key); i++ {
		if key[i] == '-' {
			continue
		}
		for _, c := range alphabet {
			if byte(c) == key[i] {
				continue
			}
			if typo := key[:i] + string(c) + key[i+1:]; accepted(typo) {
				t.Errorf("%q passed for %q", typo, key)
			}
		}
		for j := i + 1; j < len(key); j++ {
			if key[j] == '-' || key[j] == key[i] {
				continue
			}
			swapped := []byte(key)
			swapped[i], swapped[j] = swapped[j], swapped[i]
			if accepted(string(swapped)) {
				t.Errorf("%q passed for %q", swapped, key)
			}
		}
	}
	for _, text := range []string{"", "SHADE-", key[:len(key)-1], key + "A", "SHADE-0000-1111-OOOO", "dgv1_abc", "k7qm4xa2pz"} {
		if accepted(text) {
			t.Errorf("Parse(%q) took it for a key", text)
		}
	}
}

func accepted(text string) bool {
	_, ok := Parse(text)
	return ok
}
