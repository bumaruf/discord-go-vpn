package main

import (
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Without Wails' production tag, the window has the developer tools and the browser's menu.
func TestBuildsLeaveTheDeveloperToolsOut(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("needs make")
	}
	tags := regexp.MustCompile(`-tags[ =](\S+)`)
	for _, target := range []string{"app", "window", "dist"} {
		out, err := exec.Command("make", "-C", "../..", "--no-print-directory", "-n", target).CombinedOutput()
		if err != nil {
			t.Fatalf("make -n %s: %v\n%s", target, err, out)
		}
		builds := 0
		for line := range strings.Lines(string(out)) {
			if !strings.Contains(line, "go build") || !strings.Contains(line, "./cmd/shade-app") {
				continue
			}
			builds++
			var set []string
			if m := tags.FindStringSubmatch(line); m != nil {
				set = strings.Split(m[1], ",")
			}
			if !slices.Contains(set, "production") || slices.Contains(set, "devtools") {
				t.Errorf("make %s builds the app with the tags %v: %s", target, set, line)
			}
		}
		if builds == 0 {
			t.Errorf("make %s builds no app", target)
		}
	}
}
