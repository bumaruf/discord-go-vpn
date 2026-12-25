package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// appBuilds lists the commands with which make builds the app for target.
func appBuilds(t *testing.T, target string) []string {
	t.Helper()
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("needs make")
	}
	out, err := exec.Command("make", "-C", "../..", "--no-print-directory", "-n", target).CombinedOutput()
	if err != nil {
		t.Fatalf("make -n %s: %v\n%s", target, err, out)
	}
	var builds []string
	for line := range strings.Lines(string(out)) {
		if strings.Contains(line, "go build") && strings.Contains(line, "./cmd/shade-app") {
			builds = append(builds, line)
		}
	}
	if len(builds) == 0 {
		t.Fatalf("make %s builds no app", target)
	}
	return builds
}

func TestBuildsLeaveTheDeveloperToolsOut(t *testing.T) {
	tags := regexp.MustCompile(`-tags[ =](\S+)`)
	for _, target := range []string{"app", "window", "dist"} {
		for _, line := range appBuilds(t, target) {
			var set []string
			if m := tags.FindStringSubmatch(line); m != nil {
				set = strings.Split(m[1], ",")
			}
			if !slices.Contains(set, "production") || slices.Contains(set, "devtools") {
				t.Errorf("make %s builds the app with the tags %v: %s", target, set, line)
			}
		}
	}
}

// docs/install.md says what antiviruses make of the other ways.
func TestTheWindowsReleaseKeepsItsDebugInfoReadable(t *testing.T) {
	stripped := regexp.MustCompile(`[" ]-[sw][" ]`)
	builds := 0
	for _, line := range appBuilds(t, "dist") {
		if !strings.Contains(line, "GOOS=windows") {
			continue
		}
		builds++
		if !strings.Contains(line, "-compressdwarf=false") || stripped.MatchString(line) {
			t.Errorf("make dist compresses or drops the debug info: %s", line)
		}
	}
	if builds != 2 {
		t.Errorf("make dist has %d Windows builds, want 2", builds)
	}
}

func TestTheWindowsResourcesCarryTheVersionInfo(t *testing.T) {
	data, err := os.ReadFile("../../build/versioninfo.json")
	if err != nil {
		t.Fatal(err)
	}
	var info struct {
		StringFileInfo struct{ FileVersion, ProductVersion string }
	}
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatal(err)
	}
	version := info.StringFileInfo.ProductVersion
	if version == "" || info.StringFileInfo.FileVersion != version {
		t.Fatalf("versioninfo.json has the versions %+v, want one and the same", info.StringFileInfo)
	}
	var want []byte
	for _, unit := range utf16.Encode([]rune("ProductVersion\x00" + version + "\x00")) {
		want = binary.LittleEndian.AppendUint16(want, unit)
	}
	for _, name := range []string{"rsrc_windows_amd64.syso", "rsrc_windows_arm64.syso"} {
		resource, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(resource, want) {
			t.Errorf("%s doesn't carry version %s: run make syso", name, version)
		}
	}
}
