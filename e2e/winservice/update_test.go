//go:build e2e && windows

package winservice

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// TestTheInstalledServiceUpdatesItself is the shade.exe a release publishes, installed as the shade
// service under the SCM, taking the releases this test publishes with nobody asking: twice in a
// row, with the person's window following it into each. A release whose binary still says it is
// the old one is installed once.
func TestTheInstalledServiceUpdatesItself(t *testing.T) {
	mc := newMachine(t)
	files := t.TempDir()
	t.Cleanup(mc.clean)
	r := newReleases(t, files)
	for _, v := range []string{"v9.1.0", "v9.1.1", "v9.1.2", "v9.1.4"} {
		buildAs(t, r.path(v), v, r.ldflags())
	}
	data, err := os.ReadFile(r.path("v9.1.2"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.path("v9.1.3"), append(data, 0), 0o755); err != nil {
		t.Fatal(err)
	}

	run(t, r.path("v9.1.0"), "service", "install", "-quiet")
	waitFor(t, "v9.1.0 serving", func() bool { return serves(t, mc, "v9.1.0") })
	if err := exec.Command(mc.exe, "--hidden").Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the window open", func() bool { return len(windowsOpen(t, mc)) == 1 })
	// Its start turns itself on with the session, last of what it does before following the service.
	time.Sleep(5 * time.Second)

	for _, v := range []string{"v9.1.1", "v9.1.2"} {
		service, window := pid(mc.m, "shade"), windowsOpen(t, mc)
		published := time.Now()
		r.publish(t, v)
		waitFor(t, v+" serving", func() bool { return serves(t, mc, v) })
		t.Logf("%s served %s after its release", v, time.Since(published).Round(time.Second))
		if got := pid(mc.m, "shade"); got == service {
			t.Errorf("%s runs in the old process", v)
		}
		waitFor(t, "the window reopened in "+v, func() bool {
			now := windowsOpen(t, mc)
			return len(now) == 1 && !slices.Equal(now, window)
		})
	}
	// Nothing runs from the replaced files any more, so the next look removes them.
	waitFor(t, "the replaced executables removed", func() bool {
		left, _ := filepath.Glob(filepath.Join(mc.dir, "*.old*"))
		return len(left) == 0
	})

	service := pid(mc.m, "shade")
	r.publish(t, "v9.1.3")
	waitFor(t, "v9.1.3 installed", func() bool {
		now := pid(mc.m, "shade")
		return now != 0 && now != service && serves(t, mc, "v9.1.2")
	})
	service = pid(mc.m, "shade")
	time.Sleep(30 * time.Second)
	if got := pid(mc.m, "shade"); got != service {
		t.Error("a release that reports the old version was installed again")
	}

	// A service that can't serve, its pipe being taken, still takes the next release.
	stop(mc.m, "shade")
	squatter := squat(t)
	r.publish(t, "v9.1.4")
	restart(t, mc.m, "shade")
	fixed, err := os.ReadFile(r.path("v9.1.4"))
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "v9.1.4 installed by a service that can't serve", func() bool {
		data, _ := os.ReadFile(mc.exe)
		return bytes.Equal(data, fixed)
	})
	_ = squatter.Close()
	waitFor(t, "v9.1.4 serving", func() bool { return serves(t, mc, "v9.1.4") })
}

func serves(t *testing.T, mc *machine, version string) bool {
	t.Helper()
	return greeting(t, control.PipeName, pid(mc.m, "shade")) == version
}

// releases is a release server laid out as GitHub's, signing with a key of its own.
type releases struct {
	dir, url, public string
	key              ed25519.PrivateKey
	latest           atomic.Value // the version published last
}

func newReleases(t *testing.T, dir string) *releases {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r := &releases{dir: dir, key: key, public: base64.StdEncoding.EncodeToString(pub)}
	r.latest.Store("none")
	mux := http.NewServeMux()
	mux.HandleFunc("/latest/download/{file}", func(w http.ResponseWriter, req *http.Request) {
		http.ServeFile(w, req, filepath.Join(dir, r.latest.Load().(string), req.PathValue("file")))
	})
	mux.HandleFunc("/download/{tag}/{file}", func(w http.ResponseWriter, req *http.Request) {
		http.ServeFile(w, req, filepath.Join(dir, req.PathValue("tag"), req.PathValue("file")))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	r.url = srv.URL
	return r
}

func platform() string { return update.Platform(runtime.GOOS, runtime.GOARCH) }

func (r *releases) path(version string) string {
	dir := filepath.Join(r.dir, version)
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, update.ReleaseFiles[platform()])
}

// ldflags trusts these releases, and looks for them every 10 s or so.
func (r *releases) ldflags() string {
	return "-X " + updatePkg + ".publicKey=" + r.public + " -X " + updatePkg + ".releasesURL=" + r.url +
		" -X github.com/bumaruf/discord-go-vpn/internal/service.updatesSpeed=360"
}

func (r *releases) publish(t *testing.T, version string) {
	t.Helper()
	dir := filepath.Dir(r.path(version))
	m, err := update.BuildManifest(version, dir, map[string]string{platform(): update.ReleaseFiles[platform()]})
	if err != nil {
		t.Fatal(err)
	}
	manifest, signature, err := update.Sign(m, r.key)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{update.ManifestName: manifest, update.SignatureName: signature} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r.latest.Store(version)
}

// windowsOpen lists the shade.exe processes that aren't the service.
func windowsOpen(t *testing.T, mc *machine) []uint32 {
	t.Helper()
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	service := pid(mc.m, "shade")
	var open []uint32
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "shade.exe") && entry.ProcessID != service {
			open = append(open, entry.ProcessID)
		}
	}
	return open
}
