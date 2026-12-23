package update

import (
	"context"
	"os"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

// offered is the version check offers a computer on channel, or empty.
func offered(t *testing.T, url, current, pub string, channel Channel) (string, error) {
	t.Helper()
	u := testUpdater(url, current, pub)
	u.channel = channel
	m, asset, err := u.check(context.Background())
	if asset == nil {
		return "", err
	}
	return m.Version, err
}

func TestEachChannelGetsItsNewestRelease(t *testing.T) {
	pub, priv := newKey(t)
	for name, tc := range map[string]struct{ stable, beta, current, onStable, onBeta string }{
		"a beta ahead of the stable":          {"v2.0.0", "v2.1.0-beta.1", "v2.0.0", "", "v2.1.0-beta.1"},
		"the next beta":                       {"v2.0.0", "v2.1.0-beta.10", "v2.1.0-beta.9", "", "v2.1.0-beta.10"},
		"the stable the betas led to":         {"v2.1.0", "v2.1.0-beta.2", "v2.1.0-beta.2", "v2.1.0", "v2.1.0"},
		"a stable past an abandoned beta":     {"v2.0.1", "v2.0.1-beta.1", "v2.0.0", "v2.0.1", "v2.0.1"},
		"a beta kept after leaving":           {"v2.0.1", "v2.1.0-beta.1", "v2.1.0-beta.1", "", ""},
		"an old beta served again":            {"v2.0.0", "v2.1.0-beta.1", "v2.1.0-beta.2", "", ""},
		"no beta yet":                         {"v2.0.1", "", "v2.0.0", "v2.0.1", "v2.0.1"},
		"a beta before any stable":            {"", "v2.1.0-beta.1", "v2.0.0", "", "v2.1.0-beta.1"},
		"a beta served as the latest":         {"v2.1.0-beta.1", "", "v2.0.0", "", "v2.1.0-beta.1"},
		"a test build before its stable":      {"v1.1.4", "", "v2.0.0-rc.5", "", ""},
		"a test build after its stable":       {"v2.0.0", "", "v2.0.0-rc.5", "v2.0.0", "v2.0.0"},
		"a test build and its version's beta": {"v1.1.4", "v2.0.0-beta.1", "v2.0.0-rc.5", "", ""},
		"a test build and a later beta":       {"v1.1.4", "v2.0.1-beta.1", "v2.0.0-rc.5", "", "v2.0.1-beta.1"},
	} {
		t.Run(name, func(t *testing.T) {
			release := func(version string) (r release) {
				if version != "" {
					r = newRelease(t, version, []byte(version), priv)
				}
				return r
			}
			url := serveChannels(t, release(tc.stable), release(tc.beta))
			for channel, want := range map[Channel]string{Stable: tc.onStable, Beta: tc.onBeta} {
				if got, err := offered(t, url, tc.current, pub, channel); got != want || err != nil {
					t.Errorf("%s: %s is offered %q, %v; want %q", channel, tc.current, got, err, want)
				}
			}
		})
	}
}

// Publishing a beta replaces the channel's manifest and then its signature; halfway, or with
// either gone, the computer still gets the stable.
func TestABetaPublishedHalfwayIsNotInstalled(t *testing.T) {
	pub, priv := newKey(t)
	_, otherKey := newKey(t)
	stable := newRelease(t, "v2.0.1", []byte("stable"), priv)
	before, after := newRelease(t, "v2.1.0-beta.1", []byte("one"), priv), newRelease(t, "v2.1.0-beta.2", []byte("two"), priv)
	for name, beta := range map[string]release{
		"another version's signature": {manifest: after.manifest, signature: before.signature},
		"no signature":                {manifest: after.manifest},
		"no manifest":                 {signature: after.signature},
		"another key's signature":     newRelease(t, "v2.1.0-beta.2", []byte("evil"), otherKey),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := offered(t, serveChannels(t, stable, beta), "v2.0.0", pub, Beta); got != "v2.0.1" || err != nil {
				t.Errorf("offered %q, %v; want the stable v2.0.1", got, err)
			}
			if got, _ := offered(t, serveChannels(t, stable, beta), "v2.0.1", pub, Beta); got != "" {
				t.Errorf("offered %q, want nothing", got)
			}
		})
	}
}

func TestABetaInstallsFromItsOwnRelease(t *testing.T) {
	pub, priv := newKey(t)
	url := serveChannels(t, newRelease(t, "v2.0.0", []byte("stable"), priv), newRelease(t, "v2.1.0-beta.1", []byte("beta"), priv))
	up := installer(t, testUpdater(url, "v2.0.0", pub), "old")
	up.downloads(t, Beta, "v2.1.0-beta.1")
	up.installs(t, "v2.1.0-beta.1")
	up.holds(t, "beta")

	// Back on Stable before installing it, the beta is dropped.
	left := installer(t, testUpdater(url, "v2.0.0", pub), "old")
	left.downloads(t, Beta, "v2.1.0-beta.1")
	left.downloads(t, Stable, "")
	if installed, _ := left.Install(); installed != nil {
		t.Errorf("Stable installed %+v", installed)
	}
}

func TestTheChannelIsStableUntilBetaIsSaved(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", os.Getenv("XDG_CONFIG_HOME"))
	expect := func(want Channel) {
		t.Helper()
		if got := SavedChannel(); got != want {
			t.Errorf("SavedChannel = %q, want %q", got, want)
		}
	}
	expect(Stable)
	for _, c := range []Channel{Beta, Stable, Beta} {
		if err := SaveChannel(c); err != nil {
			t.Fatal(err)
		}
		expect(c)
	}
	if err := appdir.WriteFile(channelFile, []byte("nightly\n")); err != nil {
		t.Fatal(err)
	}
	expect(Stable)
}
