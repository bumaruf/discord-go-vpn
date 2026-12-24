package update

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// releaseAssets is the update.json every release signs: the single executable of
// each platform, under names links rely on.
var releaseAssets = map[string]string{
	"linux/amd64":   "shade-linux-amd64",
	"windows/amd64": "shade-windows-amd64.exe",
	"windows/arm64": "shade-windows-arm64.exe",
}

func releaseManifest(t *testing.T, key ed25519.PrivateKey) (manifest, signature []byte) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range ReleaseFiles {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := BuildManifest("v2.0.0", dir, ReleaseFiles)
	if err != nil {
		t.Fatal(err)
	}
	manifest, signature, err = Sign(m, key)
	if err != nil {
		t.Fatal(err)
	}
	return manifest, signature
}

func TestTheReleaseManifestHasOneExecutablePerPlatform(t *testing.T) {
	_, key := newKey(t)
	manifest, _ := releaseManifest(t, key)
	var m Manifest
	if err := json.Unmarshal(manifest, &m); err != nil {
		t.Fatal(err)
	}

	if len(m.Assets) != len(releaseAssets) {
		t.Errorf("the manifest has %d assets, want %d: %v", len(m.Assets), len(releaseAssets), m.Assets)
	}
	for platform, name := range releaseAssets {
		if got := m.Assets[platform].Name; got != name {
			t.Errorf("%s = %q, want %q", platform, got, name)
		}
	}
}
