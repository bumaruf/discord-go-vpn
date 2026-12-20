package update

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The v2 manifest is the one update.json every release signs: v2's single
// executable for each platform v2 ships, under names links rely on.
var v2Assets = map[string]string{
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

func TestTheReleaseManifestHasOneExecutablePerV2Platform(t *testing.T) {
	_, key := newKey(t)
	manifest, _ := releaseManifest(t, key)
	var m Manifest
	if err := json.Unmarshal(manifest, &m); err != nil {
		t.Fatal(err)
	}

	if len(m.Assets) != len(v2Assets) {
		t.Errorf("the manifest has %d assets, want %d: %v", len(m.Assets), len(v2Assets), m.Assets)
	}
	for platform, name := range v2Assets {
		if got := m.Assets[platform].Name; got != name {
			t.Errorf("%s = %q, want %q", platform, got, name)
		}
	}
	// Linux arm64 stays on v1, and the window is the executable itself.
	for platform := range m.Assets {
		if platform == "linux/arm64" || strings.HasSuffix(platform, "/app") {
			t.Errorf("the manifest offers %s", platform)
		}
	}
}

// v1Manifest is the manifest as v1.1.3 parses it (git show v1.1.3:internal/update/manifest.go):
// that release's updater is how v1 reaches v2.
type v1Manifest struct {
	Version string `json:"version"`
	Assets  map[string]struct {
		Name   string `json:"name"`
		SHA256 string `json:"sha256"`
		Size   int64  `json:"size"`
	} `json:"assets"`
}

func TestV1ReadsTheReleaseManifest(t *testing.T) {
	pub, key := newKey(t)
	manifest, signature := releaseManifest(t, key)

	// v1.1.3's Verify: the signature over the exact bytes, then the parse.
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	raw, _ := base64.StdEncoding.DecodeString(pub)
	if err != nil || !ed25519.Verify(raw, manifest, sig) {
		t.Fatal("v1 would reject the signature")
	}
	var m v1Manifest
	if err := json.Unmarshal(manifest, &m); err != nil {
		t.Fatalf("v1 would reject the manifest: %v", err)
	}
	if m.Version != "v2.0.0" {
		t.Errorf("v1 reads version %q", m.Version)
	}

	// v1.1.3's govpn looks up GOOS/GOARCH and its govpn-app GOOS/GOARCH/app.
	for _, platform := range []string{"linux/amd64", "windows/amd64", "windows/arm64"} {
		asset, ok := m.Assets[platform]
		if !ok || asset.Name != v2Assets[platform] || asset.Size != int64(len(asset.Name)) || len(asset.SHA256) != 64 {
			t.Errorf("v1's %s gets %+v, want the single executable %s", platform, asset, v2Assets[platform])
		}
	}
	for _, platform := range []string{"linux/arm64", "linux/amd64/app", "windows/amd64/app", "windows/arm64/app"} {
		if asset, ok := m.Assets[platform]; ok {
			t.Errorf("v1's %s gets %+v, want no update", platform, asset)
		}
	}
}
