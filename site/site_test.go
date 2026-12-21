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
