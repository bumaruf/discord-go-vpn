// Package site checks the landing page in public/ against what the release
// publishes and what the panel offers; the page itself is static files.
package site

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var downloadLink = regexp.MustCompile(`https://github\.com/bumaruf/shade/releases/latest/download/([^"'\s<>]+)`)

// pageDownloads lists the file names every file in public/ links to.
func pageDownloads(t *testing.T) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir("public", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range downloadLink.FindAllSubmatch(data, -1) {
			names = append(names, string(m[1]))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("the page links to no release file")
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// releaseFiles asks the Makefile, which release.yml publishes from.
func releaseFiles(t *testing.T) []string {
	t.Helper()
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	out, err := exec.Command("make", "-s", "--no-print-directory", "-C", "..", "release-files").Output()
	if err != nil {
		t.Fatalf("make release-files: %v", err)
	}
	return strings.Fields(string(out))
}

// panelDownloads lists the names in the panel's release-files.json.
func panelDownloads(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../panel/lib/release-files.json")
	if err != nil {
		t.Fatal(err)
	}
	var tree any
	if err := json.Unmarshal(data, &tree); err != nil {
		t.Fatal(err)
	}
	var names []string
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			names = append(names, v)
		case map[string]any:
			for _, child := range v {
				walk(child)
			}
		default:
			t.Fatalf("release-files.json holds %T; want names and objects of names", v)
		}
	}
	walk(tree)
	slices.Sort(names)
	return names
}

func TestEveryDownloadOnThePageIsAReleaseFile(t *testing.T) {
	release := releaseFiles(t)
	for _, name := range pageDownloads(t) {
		if !slices.Contains(release, name) {
			t.Errorf("the page links to %q, which the release does not publish (make release-files: %v)", name, release)
		}
	}
}

func TestThePageOffersTheSameDownloadsAsThePanel(t *testing.T) {
	page, panel := pageDownloads(t), panelDownloads(t)
	if !slices.Equal(page, panel) {
		t.Errorf("the page offers %v, the panel %v", page, panel)
	}
}

func TestTheInstallCommandIsThePanels(t *testing.T) {
	command := regexp.MustCompile(`curl -fsSL [^'<\n]+`)
	read := func(path string) []string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Compact(command.FindAllString(string(data), -1))
	}
	page, panel := read("public/index.html"), read("../panel/lib/downloads.ts")
	if len(page) != 1 || !slices.Equal(page, panel) {
		t.Errorf("the page shows %q, the panel %q; want one and the same command", page, panel)
	}
}

func TestTheFaviconIsTheBrandIcon(t *testing.T) {
	favicon, err := os.ReadFile("public/favicon.svg")
	if err != nil {
		t.Fatal(err)
	}
	brand, err := os.ReadFile("../build/brand/shade-icon.svg")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(favicon, brand) {
		t.Error("public/favicon.svg differs from build/brand/shade-icon.svg: copy it again")
	}
}

// deployConfig is the part of wrangler.jsonc that decides which Worker and address a deploy writes to.
type deployConfig struct {
	Name       string `json:"name"`
	WorkersDev bool   `json:"workers_dev"`
	Route      string `json:"route"`
	Routes     []struct {
		Pattern      string `json:"pattern"`
		CustomDomain bool   `json:"custom_domain"`
	} `json:"routes"`
	Assets struct {
		Directory string `json:"directory"`
	} `json:"assets"`
}

func TestOnlyProductionClaimsTheDomain(t *testing.T) {
	data, err := os.ReadFile("wrangler.jsonc")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		deployConfig
		Env map[string]deployConfig `json:"env"`
	}
	comments := regexp.MustCompile(`(?m)^\s*//.*$`)
	if err := json.Unmarshal(comments.ReplaceAll(data, nil), &config); err != nil {
		t.Fatalf("wrangler.jsonc (comments on their own lines, no trailing commas): %v", err)
	}

	if config.Assets.Directory != "public" {
		t.Errorf("the Worker serves %q, want public", config.Assets.Directory)
	}
	if len(config.Routes) != 0 || config.Route != "" || !config.WorkersDev {
		t.Error("the default config, which previews deploy, must have a workers.dev address and no route")
	}
	production := config.Env["production"]
	if production.Name != "shade-site" || production.Name == config.Name {
		t.Errorf("production is the Worker %q and the default is %q, want shade-site and another", production.Name, config.Name)
	}
	if production.WorkersDev {
		t.Error("production also answers on workers.dev")
	}
	if production.Route != "" || len(production.Routes) != 1 || production.Routes[0].Pattern != "shade.bumaruf.dev" || !production.Routes[0].CustomDomain {
		t.Errorf("production's routes are %+v, want the custom domain shade.bumaruf.dev", production.Routes)
	}
}

// The policy in public/_headers has no 'unsafe-inline', so the browser would drop these silently.
func TestThePageHasNothingInline(t *testing.T) {
	for _, name := range []string{"public/index.html", "public/share.html", "public/privacidade.html"} {
		page, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		checkNothingInline(t, name, page)
	}
}

func checkNothingInline(t *testing.T, name string, page []byte) {
	t.Helper()
	for what, inline := range map[string]*regexp.Regexp{
		"a style attribute": regexp.MustCompile(`\sstyle\s*=`),
		"a <style>":         regexp.MustCompile(`<style\b`),
		"an event handler":  regexp.MustCompile(`\son[a-z]+\s*=`),
		"an inline script":  regexp.MustCompile(`<script\b[^>]*>[^<]`),
	} {
		if found := inline.Find(page); found != nil {
			t.Errorf("%s has %s: %q", name, what, found)
		}
	}
}

// Only the share page reaches anything but the site's own files, and only provisiond.
func TestThePoliciesLetInOnlyWhatEachPageNeeds(t *testing.T) {
	headers, err := os.ReadFile("public/_headers")
	if err != nil {
		t.Fatal(err)
	}
	policies := map[string]string{}
	var path string
	for _, line := range strings.Split(string(headers), "\n") {
		if strings.HasPrefix(line, "/") {
			path = strings.TrimSpace(line)
		}
		if policy, ok := strings.CutPrefix(strings.TrimSpace(line), "Content-Security-Policy: "); ok {
			policies[path] = policy
		}
	}
	const servers = "connect-src https://vpn-api.bumaruf.dev https://vpn-api-preview.bumaruf.dev; "
	if len(policies) != 2 || policies["/share"] != strings.Replace(policies["/*"], "base-uri", servers+"base-uri", 1) {
		t.Errorf("the policies are %q, want the share page's to be the site's plus %q", policies, servers)
	}
	if !regexp.MustCompile(`^default-src 'none'(; [a-z-]+ '(self|none)')+$`).MatchString(policies["/*"]) {
		t.Errorf("the policy %q lets in more than the site's own files", policies["/*"])
	}
	if !regexp.MustCompile(`(?m)^/share\r?\n  ! Content-Security-Policy\r?$`).Match(headers) {
		t.Error("the share page keeps the site's policy too, which blocks its requests")
	}
}

// The app's notice sends people to this page, and these lists have to agree with what it says.
func TestThePrivacyPageIsWhereTheAppsSay(t *testing.T) {
	page, err := os.ReadFile("public/privacidade.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, said := range []string{"Relatórios de erro", "Sentry", "número interno da sua conta"} {
		if !bytes.Contains(page, []byte(said)) {
			t.Errorf("the privacy page doesn't say %q", said)
		}
	}
	for _, name := range []string{
		"../cmd/shade-app/frontend/src/components/ErrorReportsNotice.tsx",
		"../android/app/src/main/res/values/strings.xml",
	} {
		notice, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(notice, []byte("shade.bumaruf.dev/privacidade")) {
			t.Errorf("%s doesn't point at the privacy page", name)
		}
	}
	index, err := os.ReadFile("public/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(index, []byte(`href="/privacidade"`)) {
		t.Error("the landing page doesn't link to the privacy page")
	}
}
