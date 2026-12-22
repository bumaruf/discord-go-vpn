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

	"golang.org/x/net/html"
)

var downloadLink = regexp.MustCompile(`https://github\.com/bumaruf/discord-go-vpn/releases/latest/download/([^"'\s<>]+)`)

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

// parsePage returns the page's <html>.
func parsePage(t *testing.T) *html.Node {
	t.Helper()
	page, err := os.Open("public/index.html")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	document, err := html.Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	for node := range document.ChildNodes() {
		if node.Type == html.ElementNode {
			return node
		}
	}
	t.Fatal("the page has no <html>")
	return nil
}

func attribute(node *html.Node, key string) (value string, found bool) {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val, true
		}
	}
	return "", false
}

func announcesSoon(root *html.Node) bool {
	downloads, _ := attribute(root, "data-downloads")
	return downloads == "soon"
}

func text(node *html.Node) string {
	var all strings.Builder
	for child := range node.Descendants() {
		if child.Type == html.TextNode {
			all.WriteString(child.Data)
		}
	}
	return all.String()
}

// The workflows set SITE_RELEASE_FILES: deploy-site.yml to the files of the latest release, before
// production, and release.yml to the files of the release about to go out. Without it the test
// skips, so main stays green on both sides of the launch.
func TestThePageOffersDownloadsOnlyOnceTheyAreReleased(t *testing.T) {
	list, set := os.LookupEnv("SITE_RELEASE_FILES")
	if !set {
		t.Skip("SITE_RELEASE_FILES is not set")
	}
	released := strings.Fields(list)
	var missing []string
	for _, name := range pageDownloads(t) {
		if !slices.Contains(released, name) {
			missing = append(missing, name)
		}
	}
	soon := announcesSoon(parsePage(t))
	if !soon && len(missing) > 0 {
		t.Errorf(`the page links to %v, which the release lacks: put data-downloads="soon" back on its <html>, or publish the release first`, missing)
	}
	if soon && len(missing) == 0 {
		t.Error(`the release has every download and the page still says "Em breve": remove data-downloads="soon" from its <html>`)
	}
}

func TestEveryDownloadHidesUntilTheLaunch(t *testing.T) {
	var walk func(node *html.Node, hides bool)
	walk = func(node *html.Node, hides bool) {
		when, _ := attribute(node, "data-when")
		hides = hides || when == "launched"
		href, _ := attribute(node, "href")
		_, copies := attribute(node, "data-copy")
		download := copies || href == "#baixar" || strings.Contains(href, "/releases") || strings.Contains(node.Data, "install.sh")
		if download && !hides {
			t.Errorf(`%q %v shows before the launch: put it under data-when="launched"`, node.Data, node.Attr)
		}
		for child := range node.ChildNodes() {
			walk(child, hides)
		}
	}
	walk(parsePage(t), false)

	style, err := os.ReadFile("public/style.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := regexp.MustCompile(`:root\[data-downloads='soon'\] \[data-when='launched'\],\s*:root:not\(\[data-downloads='soon'\]\) \[data-when='soon'\] \{\s*display: none !important;`)
	if !rule.Match(style) {
		t.Error("style.css no longer hides what data-when names")
	}
}

func TestThePageAnnouncesEverySystemBeforeTheLaunch(t *testing.T) {
	root := parsePage(t)
	if !announcesSoon(root) {
		t.Skip("the downloads are out")
	}
	for node := range root.Descendants() {
		if when, _ := attribute(node, "data-when"); when != "soon" || node.Data != "section" {
			continue
		}
		for _, want := range []string{"Em breve", "Windows", "Linux", "Android"} {
			if !strings.Contains(text(node), want) {
				t.Errorf("the section shown before the launch does not say %q", want)
			}
		}
		return
	}
	t.Error(`no <section data-when="soon"> takes the place of the downloads`)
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
	for _, name := range []string{"public/index.html", "public/share.html"} {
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
