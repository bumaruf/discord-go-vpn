package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

// Version is set from the release tag by the Makefile; "dev" never updates.
var Version = "dev"

// publicKey verifies update.json.sig. Empty disables updates: docs in README.md → Atualização automática.
// It and releasesURL are vars only so the upgrade e2e can build against its own release (-X).
var publicKey = "UmfK2XPQGeVCI6k2aF9feMhN32NCnFQ4ogeQqtZ+xL4="

var releasesURL = "https://github.com/bumaruf/shade/releases"

// Where each channel's manifest is, without the API's rate limit: GitHub redirects latest to the
// newest release that isn't a prerelease, and build/release.sh keeps the newest beta's signed
// manifest in a prerelease of its own, tagged beta.
const (
	stableManifest = "/latest/download/"
	betaManifest   = "/download/beta/"
)

// relaunchedEnv marks the process Relaunch started.
const relaunchedEnv = "VPN_UPDATE_RELAUNCHED"

const (
	checkTimeout = 10 * time.Second
	// downloadStall gives up on a download that stopped, and downloadTimeout on one that
	// trickles: a slow connection still gets the release.
	downloadStall   = time.Minute
	downloadTimeout = time.Hour
	maxManifestSize = 64 << 10
	tempPattern     = ".discord-go-vpn-update-*"
)

var errNotFound = errors.New("o GitHub respondeu HTTP 404")

// errNoManifest is a release without update.json, as every release published before the
// updater was, or no release at all, as before the first beta.
var errNoManifest = errors.New("release sem " + ManifestName)

type updater struct {
	client      *http.Client
	releasesURL string
	version     string
	publicKey   string
	platform    string
	channel     Channel
}

// Progress receives the download of a newer release as it goes; total is the
// size the signed manifest promises.
type Progress func(version string, done, total int64)

// Installed is a newer release already written over the running executable.
type Installed struct {
	Version string
	exe     string
}

// Updater brings this build's newer releases in two steps, so the download can come long before
// the moment to change the executable. Its methods take turns.
type Updater struct {
	build updater
	exe   string
	// exeErr is why the running executable is unknown, if so.
	exeErr error

	mu      sync.Mutex
	waiting *downloaded
}

// downloaded is a release beside the executable, checked against its signed manifest.
type downloaded struct {
	version, path string
	asset         Asset
}

// New updates the running executable. It resolves it now: once replaced, Linux names the
// running file as deleted.
func New() *Updater {
	exe, err := executable()
	return &Updater{exe: exe, exeErr: err, build: updater{
		client:      http.DefaultClient,
		releasesURL: releasesURL,
		version:     Version,
		publicKey:   publicKey,
		platform:    Platform(runtime.GOOS, runtime.GOARCH),
	}}
}

// Download leaves channel's newest release beside the executable for Install, and returns its
// version, or empty without a newer one or in a dev build. One already waiting there stays,
// also after an error. progress may be nil.
func (up *Updater) Download(ctx context.Context, channel Channel, progress Progress) (string, error) {
	if !up.build.enabled() {
		return "", nil
	}
	if up.exeErr != nil {
		return "", up.exeErr
	}
	up.mu.Lock()
	defer up.mu.Unlock()
	u := up.build
	u.channel = channel
	removeLeftovers(up.exe, up.waiting)

	m, asset, err := u.check(ctx)
	if err != nil {
		return "", err
	}
	if asset != nil && installedBefore(up.exe, *asset, time.Now()) {
		asset = nil
	}
	if asset == nil {
		up.discard()
		return "", nil
	}
	if w := up.waiting; w != nil && w.asset.SHA256 == asset.SHA256 {
		if _, err := os.Stat(w.path); err == nil {
			return w.version, nil
		}
	}
	if progress != nil {
		progress(m.Version, 0, asset.Size)
	}
	path, err := u.download(ctx, m.Version, *asset, filepath.Dir(up.exe), progress)
	if err != nil {
		return "", err
	}
	up.discard()
	up.waiting = &downloaded{version: m.Version, path: path, asset: *asset}
	return m.Version, nil
}

func (up *Updater) discard() {
	if up.waiting != nil {
		_ = os.Remove(up.waiting.path)
		up.waiting = nil
	}
}

// Install puts the downloaded release over the executable, under the executable's own name
// whatever the asset is called: an install under an old name updates in place (docs/legacy.md).
// The caller then runs it with Relaunch or, on Windows, exits for the SCM to start it. Without
// one downloaded it returns nil; one it couldn't put in place keeps waiting.
func (up *Updater) Install() (*Installed, error) {
	up.mu.Lock()
	defer up.mu.Unlock()
	w := up.waiting
	if w == nil {
		return nil, nil
	}
	if err := replace(up.exe, w.path); err != nil {
		return nil, fmt.Errorf("não consegui substituir %s: %w", up.exe, err)
	}
	up.waiting = nil
	rememberInstall(w.asset, time.Now())
	return &Installed{Version: w.version, exe: up.exe}, nil
}

// Enabled reports whether this build looks for updates at all.
func Enabled() bool {
	return updater{version: Version, publicKey: publicKey}.enabled()
}

func (u updater) enabled() bool {
	return u.publicKey != "" && semver.IsValid(u.version)
}

// check returns the newest manifest u.channel offers and this platform's asset, or a nil asset
// when none is newer than this version with a build for this platform. One place failing
// doesn't hide what the other offers.
func (u updater) check(ctx context.Context) (Manifest, *Asset, error) {
	key, err := parsePublicKey(u.publicKey)
	if err != nil {
		return Manifest{}, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	places := []string{stableManifest}
	if u.channel == Beta {
		places = append(places, betaManifest)
	}
	newest := Manifest{Version: u.version}
	var found *Asset
	var errs []error
	for _, place := range places {
		m, err := u.manifest(ctx, place, key)
		if err != nil {
			if !errors.Is(err, errNoManifest) {
				errs = append(errs, err)
			}
			continue
		}
		// A beta's manifest is signed too: served as the latest release, it still isn't stable.
		if u.channel != Beta && semver.Prerelease(m.Version) != "" {
			continue
		}
		asset, ok := m.Assets[u.platform]
		if ok && semver.Compare(m.Version, newest.Version) > 0 {
			newest, found = m, &asset
		}
	}
	if found == nil {
		return Manifest{}, nil, errors.Join(errs...)
	}
	return newest, found, nil
}

func (u updater) manifest(ctx context.Context, place string, key ed25519.PublicKey) (Manifest, error) {
	manifest, err := u.fetch(ctx, u.releasesURL+place+ManifestName)
	if errors.Is(err, errNotFound) {
		return Manifest{}, errNoManifest
	}
	if err != nil {
		return Manifest{}, err
	}
	signature, err := u.fetch(ctx, u.releasesURL+place+SignatureName)
	if err != nil {
		return Manifest{}, err
	}
	return Verify(manifest, signature, key)
}

func (u updater) fetch(ctx context.Context, url string) ([]byte, error) {
	resp, err := u.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, maxManifestSize))
}

func (u updater) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("não consegui falar com o GitHub: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, fmt.Errorf("%w para %s", errNotFound, url)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("o GitHub respondeu HTTP %d para %s", resp.StatusCode, url)
	}
	return resp, nil
}

// download writes the asset into dir, beside the executable, so replacing it is
// a rename on the same file system, and returns the file only if its size and
// SHA-256 match the signed manifest.
func (u updater) download(ctx context.Context, version string, asset Asset, dir string, progress Progress) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	stalled := time.AfterFunc(downloadStall, cancel)
	defer stalled.Stop()

	resp, err := u.get(ctx, u.releasesURL+"/download/"+version+"/"+asset.Name)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	f, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return "", fmt.Errorf("não consegui gravar a atualização em %s: %w", dir, err)
	}
	hash := sha256.New()
	body := &progressReader{r: io.LimitReader(resp.Body, asset.Size+1), report: func(done int64) {
		stalled.Reset(downloadStall)
		if progress != nil {
			progress(version, done, asset.Size)
		}
	}}
	n, copyErr := io.Copy(io.MultiWriter(f, hash), body)
	closeErr := f.Close()
	err = errors.Join(copyErr, closeErr)
	if err == nil && (n != asset.Size || hex.EncodeToString(hash.Sum(nil)) != asset.SHA256) {
		err = errors.New("o arquivo baixado não confere com o manifesto assinado")
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o755)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", fmt.Errorf("download da versão %s falhou: %w", version, err)
	}
	return f.Name(), nil
}

// removeLeftovers deletes what an earlier update left beside exe, except the release still
// waiting: a download interrupted before the rename and, on Windows, the replaced executables.
func removeLeftovers(exe string, waiting *downloaded) {
	removeOld(exe)
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), tempPattern))
	for _, path := range matches {
		if waiting == nil || path != waiting.path {
			_ = os.Remove(path)
		}
	}
}

func executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

type progressReader struct {
	r      io.Reader
	done   int64
	report func(done int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	p.report(p.done)
	return n, err
}
