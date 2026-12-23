package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"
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

// installer updates exe, a file of its own holding contents, from url, with a config folder of
// its own.
func installer(t *testing.T, u updater, contents string) *Updater {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", os.Getenv("XDG_CONFIG_HOME"))
	exe := filepath.Join(t.TempDir(), "shade")
	if err := os.WriteFile(exe, []byte(contents), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Updater{build: u, exe: exe}
}

func (up *Updater) downloads(t *testing.T, channel Channel, want string) {
	t.Helper()
	if got, err := up.Download(context.Background(), channel, nil); err != nil || got != want {
		t.Fatalf("Download = %q, %v; want %q", got, err, want)
	}
}

func (up *Updater) installs(t *testing.T, want string) {
	t.Helper()
	if got, err := up.Install(); err != nil || got == nil || got.Version != want {
		t.Fatalf("Install = %+v, %v; want %s", got, err, want)
	}
}

func (up *Updater) holds(t *testing.T, want string) {
	t.Helper()
	if got, _ := os.ReadFile(up.exe); string(got) != want {
		t.Fatalf("the executable holds %q, want %q", got, want)
	}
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

	removeLeftovers(exe, nil)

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

	up := installer(t, testUpdater(url, "v1.1.3", pub), "old")
	exe := filepath.Join(filepath.Dir(up.exe), "govpn")
	if err := os.Rename(up.exe, exe); err != nil {
		t.Fatal(err)
	}
	up.exe = exe
	installDir := filepath.Dir(exe)
	if err := os.WriteFile(filepath.Join(installDir, "govpn-app"), []byte("old app"), 0o755); err != nil {
		t.Fatal(err)
	}
	up.downloads(t, Stable, "v2.1.0")
	up.installs(t, "v2.1.0")
	up.holds(t, "new")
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

func TestADownloadedReleaseWaitsUntilItIsInstalled(t *testing.T) {
	pub, key := newKey(t)
	first, second := newRelease(t, "v1.1.0", []byte("first"), key), newRelease(t, "v1.2.0", []byte("second"), key)
	up := installer(t, testUpdater(serve(t, first), "v1.0.0", pub), "old")
	files := func() int {
		entries, _ := os.ReadDir(filepath.Dir(up.exe))
		return len(entries)
	}
	if installed, err := up.Install(); installed != nil || err != nil {
		t.Fatalf("Install before any download = %+v, %v", installed, err)
	}

	up.downloads(t, Stable, "v1.1.0")
	up.holds(t, "old")
	// The release is gone, and another look finds what it already has.
	delete(first.binaries, "v1.1.0/discord-go-vpn")
	up.build.releasesURL = serve(t, first)
	up.downloads(t, Stable, "v1.1.0")

	up.build.releasesURL = "http://127.0.0.1:1"
	if _, err := up.Download(context.Background(), Stable, nil); err == nil {
		t.Fatal("no error without GitHub")
	}
	if files() != 2 {
		t.Fatal("a failed look dropped the release waiting")
	}

	up.build.releasesURL = serve(t, second)
	up.downloads(t, Stable, "v1.2.0")
	if files() != 2 {
		t.Error("the release a newer one replaced was left behind")
	}
	exe := up.exe
	up.exe = filepath.Join(filepath.Dir(exe), "gone", "shade")
	if _, err := up.Install(); err == nil {
		t.Fatal("replaced a file in no folder")
	}
	up.exe = exe
	up.installs(t, "v1.2.0")
	up.holds(t, "second")
}

func TestAReleaseTakenBackIsNotInstalled(t *testing.T) {
	pub, key := newKey(t)
	up := installer(t, testUpdater(serve(t, newRelease(t, "v1.1.0", []byte("bad"), key)), "v1.0.0", pub), "old")
	up.downloads(t, Stable, "v1.1.0")
	up.build.releasesURL = serve(t, newRelease(t, "v1.0.0", []byte("old"), key))
	up.downloads(t, Stable, "")
	if installed, _ := up.Install(); installed != nil {
		t.Errorf("installed %+v", installed)
	}
}

// Each step is a new process of the same old version, as when a release's binary reports it.
func TestAReleaseThatDoesNotTakeIsNotInstalledAgain(t *testing.T) {
	pub, key := newKey(t)
	r := newRelease(t, "v1.1.0", []byte("still says v1.0.0"), key)
	url := serve(t, r)
	up := installer(t, testUpdater(url, "v1.0.0", pub), "old")
	again := func() *Updater { return &Updater{build: up.build, exe: up.exe} }
	up.downloads(t, Stable, "v1.1.0")
	up.installs(t, "v1.1.0")

	t.Run("by its executable alone", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		t.Setenv("APPDATA", os.Getenv("XDG_CONFIG_HOME"))
		again().downloads(t, Stable, "")
	})
	t.Run("with the old executable put back", func(t *testing.T) {
		if err := os.WriteFile(up.exe, []byte("old"), 0o755); err != nil {
			t.Fatal(err)
		}
		again().downloads(t, Stable, "")
		asset := Asset{SHA256: hashOf(t, []byte("still says v1.0.0"))}
		if now := time.Now(); !installedBefore(up.exe, asset, now.Add(23*time.Hour)) || installedBefore(up.exe, asset, now.Add(25*time.Hour)) {
			t.Error("it waits a day for another try")
		}
	})
	t.Run("the next release comes", func(t *testing.T) {
		next := again()
		next.build.releasesURL = serve(t, newRelease(t, "v1.2.0", []byte("fixed"), key))
		next.downloads(t, Stable, "v1.2.0")
		next.installs(t, "v1.2.0")
		next.holds(t, "fixed")
	})
}

func hashOf(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := hashFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

// slowBody sends one byte each pause.
type slowBody struct {
	ctx   context.Context
	left  int
	pause time.Duration
}

func (b *slowBody) RoundTrip(req *http.Request) (*http.Response, error) {
	b.ctx = req.Context()
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(b), Request: req}, nil
}

func (b *slowBody) Read(p []byte) (int, error) {
	if b.left == 0 {
		return 0, io.EOF
	}
	select {
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	case <-time.After(b.pause):
		b.left--
		return copy(p, "x"), nil
	}
}

func TestASlowDownloadFinishesAndAStuckOneEnds(t *testing.T) {
	const size = 20
	asset := Asset{Name: "shade", Size: size, SHA256: hashOf(t, bytes.Repeat([]byte("x"), size))}
	for _, tc := range []struct {
		name  string
		pause time.Duration
		ok    bool
		takes time.Duration
	}{
		{"slow", 50 * time.Second, true, size * 50 * time.Second},
		{"stuck", 24 * time.Hour, false, time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				u := updater{client: &http.Client{Transport: &slowBody{left: size, pause: tc.pause}}}
				_, err := u.download(t.Context(), "v1.1.0", asset, t.TempDir(), nil)
				if (err == nil) != tc.ok || time.Since(start) != tc.takes {
					t.Errorf("after %s: %v", time.Since(start), err)
				}
			})
		})
	}
}

func TestAStartAfterOneThatDidNotLastLooksForAnUpdateFirst(t *testing.T) {
	pub, key := newKey(t)
	up := installer(t, testUpdater(serve(t, newRelease(t, "v1.1.0", []byte("fixed"), key)), "v1.0.0", pub), "broken")

	if installed := up.Rescue(context.Background()); installed != nil {
		t.Fatalf("the first start installed %+v before serving", installed)
	}
	Settled()
	if installed := up.Rescue(context.Background()); installed != nil {
		t.Fatalf("a start after one that worked installed %+v before serving", installed)
	}
	installed := up.Rescue(context.Background())
	if installed == nil || installed.Version != "v1.1.0" {
		t.Fatalf("a start after one that didn't last installed %+v", installed)
	}
	up.holds(t, "fixed")
}

func TestAServiceThatKeepsFailingLooksOnceAMinute(t *testing.T) {
	installer(t, updater{}, "")
	start := time.Now()
	for _, tc := range []struct {
		after time.Duration
		want  time.Duration
	}{
		{0, 0}, {3 * time.Second, 30 * time.Second}, {6 * time.Second, 0}, {62 * time.Second, 0},
		{64 * time.Second, time.Minute}, {67 * time.Second, 0}, {3 * time.Minute, 2 * time.Minute},
	} {
		if got := rescueDue(start.Add(tc.after)); got != tc.want {
			t.Errorf("after %s: looks for %s", tc.after, got)
		}
	}
}

func TestAServiceThatCannotKeepRecordsLooksAtEveryStart(t *testing.T) {
	installer(t, updater{}, "")
	// A file where the folder goes: root writes through permissions.
	if err := os.WriteFile(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "shade"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if rescueDue(time.Now()) == 0 {
			t.Error("not due")
		}
	}
}
