package mobile

import (
	"encoding/xml"
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"
)

const (
	appSource = "../android/app/src/main/"
	kotlinDir = "java/io/github/bumaruf/discordgovpn/"
)

type component struct {
	Name       string     `xml:"http://schemas.android.com/apk/res/android name,attr"`
	Exported   string     `xml:"http://schemas.android.com/apk/res/android exported,attr"`
	Permission string     `xml:"http://schemas.android.com/apk/res/android permission,attr"`
	Affinity   *string    `xml:"http://schemas.android.com/apk/res/android taskAffinity,attr"`
	Filters    []struct{} `xml:"intent-filter"`
}

type androidManifest struct {
	Activities []component `xml:"application>activity"`
	Aliases    []component `xml:"application>activity-alias"`
	Services   []component `xml:"application>service"`
	Receivers  []component `xml:"application>receiver"`
	Providers  []component `xml:"application>provider"`
}

func readAppFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(appSource + path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func readManifest(t *testing.T) androidManifest {
	t.Helper()
	var m androidManifest
	if err := xml.Unmarshal([]byte(readAppFile(t, "AndroidManifest.xml")), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTheAppExportsOnlyTheLauncherAndTheTile(t *testing.T) {
	m := readManifest(t)
	exported := map[string]string{}
	for _, group := range [][]component{m.Activities, m.Aliases, m.Services, m.Receivers, m.Providers} {
		for _, c := range group {
			if c.Exported != "false" {
				exported[c.Name] = c.Permission
			}
		}
	}
	want := map[string]string{
		".MainActivity": "",
		".TunnelTile":   "android.permission.BIND_QUICK_SETTINGS_TILE",
	}
	if !maps.Equal(exported, want) {
		t.Errorf("exported components and their permissions = %v, want %v", exported, want)
	}
}

func TestTheTileConnectsThroughAnInternalComponent(t *testing.T) {
	var connect *component
	for _, c := range readManifest(t).Activities {
		if c.Name == ".ConnectActivity" {
			connect = &c
		}
	}
	if connect == nil {
		t.Fatal("the manifest has no .ConnectActivity")
	}
	if connect.Exported != "false" || len(connect.Filters) != 0 {
		t.Errorf("ConnectActivity = %+v, want it internal and without intent filters", *connect)
	}
	if connect.Affinity == nil || *connect.Affinity != "" {
		t.Error("ConnectActivity shares a task, want an empty taskAffinity")
	}

	if !strings.Contains(readAppFile(t, kotlinDir+"TunnelTile.kt"), "ConnectActivity::class.java") {
		t.Error("TunnelTile.kt doesn't open ConnectActivity")
	}
	if !strings.Contains(readAppFile(t, kotlinDir+"MainActivity.kt"), "ConnectActivity.takeRequest()") {
		t.Error("MainActivity.kt doesn't take ConnectActivity's request")
	}
	if regexp.MustCompile(`(get\w*|has)Extra|\.extras`).MatchString(readAppFile(t, kotlinDir+"MainActivity.kt")) {
		t.Error("MainActivity.kt reads an intent extra; a request of the app's own goes through an internal component")
	}
}
