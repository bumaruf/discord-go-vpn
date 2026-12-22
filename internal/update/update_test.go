package update

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testPlatform = "linux/amd64"

type release struct {
	manifest, signature []byte
	binaries            map[string][]byte // path under /download/ → contents
}

func newRelease(t *testing.T, version string, binary []byte, key ed25519.PrivateKey) release {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "discord-go-vpn"), binary, 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := BuildManifest(version, dir, map[string]string{testPlatform: "discord-go-vpn"})
	if err != nil {
		t.Fatal(err)
	}
	manifest, signature, err := Sign(m, key)
	if err != nil {
		t.Fatal(err)
	}
	return release{manifest, signature, map[string][]byte{version + "/discord-go-vpn": binary}}
}

func serve(t *testing.T, latest release) string {
	t.Helper()
	return serveChannels(t, latest, release{})
}

// serveChannels serves latest as GitHub's latest release and beta's manifest where the beta
// channel's is; a zero release answers 404.
func serveChannels(t *testing.T, latest, beta release) string {
	t.Helper()
	files := map[string][]byte{
		stableManifest + ManifestName: latest.manifest, stableManifest + SignatureName: latest.signature,
		betaManifest + ManifestName: beta.manifest, betaManifest + SignatureName: beta.signature,
	}
	for _, r := range []release{latest, beta} {
		for path, data := range r.binaries {
			files["/download/"+path] = data
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		data := files[req.URL.Path]
		if data == nil {
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func newKey(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(pub), priv
}

func testUpdater(url, version, pub string) updater {
	return updater{client: http.DefaultClient, releasesURL: url, version: version, publicKey: pub, platform: testPlatform}
}

func TestCheckFindsNewerRelease(t *testing.T) {
	pub, priv := newKey(t)
	url := serve(t, newRelease(t, "v1.2.0", []byte("new"), priv))

	m, asset, err := testUpdater(url, "v1.1.9", pub).check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if asset == nil || m.Version != "v1.2.0" || asset.Name != "discord-go-vpn" {
		t.Fatalf("got %+v, %+v; want v1.2.0's asset", m, asset)
	}
}

func TestCheckIgnoresSameOrOlderRelease(t *testing.T) {
	pub, priv := newKey(t)
	url := serve(t, newRelease(t, "v1.2.0", []byte("new"), priv))

	for _, current := range []string{"v1.2.0", "v1.10.0"} {
		if _, asset, err := testUpdater(url, current, pub).check(context.Background()); err != nil || asset != nil {
			t.Errorf("current %s: got asset %+v, err %v; want neither", current, asset, err)
		}
	}
}

func TestCheckIgnoresMissingPlatform(t *testing.T) {
	pub, priv := newKey(t)
	url := serve(t, newRelease(t, "v1.2.0", []byte("new"), priv))
	u := testUpdater(url, "v1.0.0", pub)
	u.platform = "windows/arm64"

	if _, asset, err := u.check(context.Background()); err != nil || asset != nil {
		t.Fatalf("got asset %+v, err %v; want neither", asset, err)
	}
}

func TestCheckIgnoresReleaseWithoutManifest(t *testing.T) {
	pub, _ := newKey(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)

	if _, asset, err := testUpdater(srv.URL, "v1.0.0", pub).check(context.Background()); err != nil || asset != nil {
		t.Fatalf("got asset %+v, err %v; want neither", asset, err)
	}
}

func TestCheckRejectsForeignSignature(t *testing.T) {
	pub, _ := newKey(t)
	_, otherPriv := newKey(t)
	url := serve(t, newRelease(t, "v9.0.0", []byte("evil"), otherPriv))

	if _, _, err := testUpdater(url, "v1.0.0", pub).check(context.Background()); err == nil {
		t.Fatal("a manifest signed by another key was accepted")
	}
}

func TestCheckRejectsEditedManifest(t *testing.T) {
	pub, priv := newKey(t)
	r := newRelease(t, "v1.2.0", []byte("new"), priv)
	r.manifest = []byte(strings.Replace(string(r.manifest), "v1.2.0", "v1.3.0", 1))

	if _, _, err := testUpdater(serve(t, r), "v1.0.0", pub).check(context.Background()); err == nil {
		t.Fatal("an edited manifest was accepted")
	}
}

func TestDownloadVerifiesHash(t *testing.T) {
	pub, priv := newKey(t)
	r := newRelease(t, "v1.2.0", []byte("new"), priv)
	u := testUpdater(serve(t, r), "v1.0.0", pub)
	m, asset, err := u.check(context.Background())
	if err != nil || asset == nil {
		t.Fatalf("check: %+v, %v", asset, err)
	}

	dir := t.TempDir()
	path, err := u.download(context.Background(), m.Version, *asset, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "new" {
		t.Fatalf("downloaded %q, want %q", got, "new")
	}

	r.binaries["v1.2.0/discord-go-vpn"] = []byte("bad")
	if _, err := testUpdater(serve(t, r), "v1.0.0", pub).download(context.Background(), m.Version, *asset, dir, nil); err == nil {
		t.Fatal("a binary that doesn't match the manifest was accepted")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("the rejected download was left in %s: %v", dir, entries)
	}
}

func TestReplace(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "discord-go-vpn")
	downloaded := filepath.Join(dir, ".update")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(downloaded, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := replace(exe, downloaded); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "new" {
		t.Fatalf("executable holds %q, want %q", got, "new")
	}
}

func TestRemoveLeftoversDeletesInterruptedDownloads(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "discord-go-vpn")
	for _, name := range []string{"discord-go-vpn", ".discord-go-vpn-update-123", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	removeLeftovers(exe)

	var names []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, " ") != "discord-go-vpn notes.txt" {
		t.Fatalf("left %v, want only the executable and notes.txt", names)
	}
}

func TestEnabled(t *testing.T) {
	pub, _ := newKey(t)
	for _, tc := range []struct {
		version, key string
		want         bool
	}{
		{"v1.0.0", pub, true},
		{"dev", pub, false},
		{"v1.0.0", "", false},
	} {
		if got := testUpdater("", tc.version, tc.key).enabled(); got != tc.want {
			t.Errorf("version %q, key %q: enabled = %v, want %v", tc.version, tc.key, got, tc.want)
		}
	}
}

// The executable updates in place under its own name; an app installed beside it
// (govpn-app, shade-app) is no longer updated, since the window is the executable.
func TestAnOldNameUpdatesInPlaceFromTheNewAsset(t *testing.T) {
	pub, key := newKey(t)
	name := ReleaseFiles[testPlatform]
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := BuildManifest("v2.1.0", dir, map[string]string{testPlatform: name})
	if err != nil {
		t.Fatal(err)
	}
	manifest, signature, err := Sign(m, key)
	if err != nil {
		t.Fatal(err)
	}
	url := serve(t, release{manifest, signature, map[string][]byte{"v2.1.0/" + name: []byte("new")}})

	installDir := t.TempDir()
	exe := filepath.Join(installDir, "govpn")
	for path, data := range map[string]string{exe: "old", filepath.Join(installDir, "govpn-app"): "old app"} {
		if err := os.WriteFile(path, []byte(data), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	installed, err := testUpdater(url, "v1.1.3", pub).installOver(context.Background(), exe, nil)
	if err != nil || installed == nil || installed.Version != "v2.1.0" {
		t.Fatalf("installOver = %+v, %v", installed, err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "new" {
		t.Errorf("govpn = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(installDir, "govpn-app")); string(got) != "old app" {
		t.Errorf("govpn-app = %q, want it left alone", got)
	}
	entries, _ := os.ReadDir(installDir)
	var left []string
	for _, e := range entries {
		// Windows can't delete the running exe: it moves it aside, deleted at the next start.
		if runtime.GOOS == "windows" && e.Name() == filepath.Base(exe)+".old" {
			continue
		}
		left = append(left, e.Name())
	}
	if len(left) != 2 {
		t.Errorf("the update left %v, want only govpn and govpn-app", left)
	}
}
