//go:build e2e

package e2e

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

const (
	updatePkg = "github.com/bumaruf/discord-go-vpn/internal/update"
	// A build downloads, starts and answers within it.
	releaseTimeout = 2 * time.Minute
)

// release is a server of releases of this checkout, laid out as GitHub's.
type release struct {
	url    string
	key    ed25519.PrivateKey
	public string
	dir    string // each release's files, in a folder named by its version
	// manifests is the version whose manifest each place serves: latest, and the tag beta.
	manifests map[string]string
	// pace, in the ldflags, has the service look for updates faster; empty is as people get it.
	pace string
}

func startRelease(t *testing.T) *release {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	// On every address: the pcs of pc_test.go reach it on the server's public one.
	listener, err := net.Listen("tcp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	r := &release{url: fmt.Sprintf("http://%s:%d", serverPublic, listener.Addr().(*net.TCPAddr).Port), key: key, public: base64.StdEncoding.EncodeToString(pub), dir: t.TempDir(), manifests: map[string]string{}}
	// GitHub's layout: latest/download/<file> and download/<tag>/<file>.
	mux := http.NewServeMux()
	mux.HandleFunc("/latest/download/{file}", func(w http.ResponseWriter, req *http.Request) {
		http.ServeFile(w, req, filepath.Join(r.dir, r.manifests["latest"], req.PathValue("file")))
	})
	mux.HandleFunc("/download/{tag}/{file}", func(w http.ResponseWriter, req *http.Request) {
		tag := req.PathValue("tag")
		if version, ok := r.manifests[tag]; ok {
			tag = version
		}
		http.ServeFile(w, req, filepath.Join(r.dir, tag, req.PathValue("file")))
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(func() { _ = srv.Close() })
	return r
}

// ldflags makes a release build that trusts this release: the e2e-only key and URL.
func (r *release) ldflags(version string) string {
	return "-X " + updatePkg + ".Version=" + version +
		" -X " + updatePkg + ".publicKey=" + r.public +
		" -X " + updatePkg + ".releasesURL=" + r.url + r.pace
}

// publish serves bin as version's release, under the name the release files carry, and its
// manifest at place too: latest, or beta as build/release.sh keeps the channel's.
func (r *release) publish(t *testing.T, place, version, bin string) {
	t.Helper()
	dir := filepath.Join(r.dir, version)
	platform := update.Platform(runtime.GOOS, runtime.GOARCH)
	name := update.ReleaseFiles[platform]
	data, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, name), string(data), 0o755)
	m, err := update.BuildManifest(version, dir, map[string]string{platform: name})
	if err != nil {
		t.Fatal(err)
	}
	manifest, signature, err := update.Sign(m, r.key)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, update.ManifestName), string(manifest), 0o644)
	writeFile(t, filepath.Join(dir, update.SignatureName), string(signature), 0o644)
	r.manifests[place] = version
}

func buildRelease(t *testing.T, r *release, version string) string {
	t.Helper()
	bin := filepath.Join(env.work, "shade-"+version)
	goBuild(t, "..", bin, r.ldflags(version), "./cmd/shade")
	return bin
}

func goBuild(t *testing.T, dir, out, ldflags, pkg string) {
	t.Helper()
	cmd := exec.Command("go", "build", "-buildvcs=false", "-ldflags", ldflags, "-o", out, pkg)
	cmd.Dir = dir
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building %s in %s: %v\n%s", pkg, dir, err, output)
	}
}

// waitHello waits until the service that dial reaches answers as version.
func waitHello(t *testing.T, dial func() (*control.Conn, error), version string) {
	t.Helper()
	var seen string
	err := waitUntil(releaseTimeout, func() bool {
		conn, err := dial()
		if err != nil {
			return false
		}
		defer conn.Close()
		_ = conn.Raw().SetReadDeadline(time.Now().Add(2 * time.Second))
		var e control.Event
		if conn.Receive(&e) != nil || e.Hello == nil {
			return false
		}
		seen = e.Hello.Version
		return seen == version
	})
	if err != nil {
		t.Fatalf("no service answered as %s (last: %q): %v", version, seen, err)
	}
}

// waitRestartOrClose waits for the old service to announce the restart, or to
// close the connection without it: it may go before the event is sent.
// The new version's hello is the proof.
func waitRestartOrClose(t *testing.T, c *controlClient, version string) {
	t.Helper()
	deadline := time.After(waitTimeout)
	for {
		select {
		case e, ok := <-c.events:
			if !ok || (e.Session != nil && e.Session.Restart == version) {
				return
			}
			if e.Session != nil && e.Session.Error != "" {
				t.Fatalf("the old service failed to update: %s", e.Session.Error)
			}
		case <-deadline:
			t.Fatalf("the old service never restarted into %s", version)
		}
	}
}

func runCmd(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
}

func writeFile(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}
