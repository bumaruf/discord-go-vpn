//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// discordScript stands in for Discord: named Discord, so the client's pkill -x finds it, and
// never exec'ing, so it keeps the name. It records its pid, the namespace it was opened in and
// the source address the gateway saw in %[1]s, then idles like the app. The folder is written
// into the script because the service opens Discord with the desktop session's environment.
const discordScript = `#!/bin/sh
out="%[1]s/$(date +%%s%%N)"
ns=$(ip netns identify $$)
source=$(curl -s -m 5 http://` + serverAddr + `:` + gatewayPort + `/)
printf 'pid=%%s ns=%%s source=%%s\n' "$$" "$ns" "$source" > "$out.tmp" && mv "$out.tmp" "$out"
while :; do sleep 1; done
`

// discordStub is the Discord a client or the service opens: path is the executable, records
// the folder where each run leaves what it saw.
type discordStub struct {
	path    string
	records string
}

func newDiscordStub(t *testing.T, dir string) discordStub {
	t.Helper()
	d := discordStub{path: filepath.Join(dir, "Discord"), records: filepath.Join(dir, "discord")}
	if err := os.MkdirAll(d.records, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(d.path, []byte(fmt.Sprintf(discordScript, d.records)), 0o755); err != nil {
		t.Fatal(err)
	}
	return d
}

type discordRun struct {
	pid    int
	ns     string
	source string // as the gateway saw it; empty when it was unreachable
}

func (r discordRun) alive() bool {
	return syscall.Kill(r.pid, 0) == nil
}

// runs returns what each Discord opened recorded, oldest first.
func (d discordStub) runs(t *testing.T) []discordRun {
	t.Helper()
	entries, err := os.ReadDir(d.records)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".tmp") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	runs := make([]discordRun, 0, len(names))
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(d.records, name))
		if err != nil {
			t.Fatal(err)
		}
		fields := map[string]string{}
		for _, kv := range strings.Fields(string(raw)) {
			k, v, _ := strings.Cut(kv, "=")
			fields[k] = v
		}
		pid, err := strconv.Atoi(fields["pid"])
		if err != nil {
			t.Fatalf("Discord record %q: %v", raw, err)
		}
		runs = append(runs, discordRun{pid: pid, ns: fields["ns"], source: fields["source"]})
	}
	return runs
}

func (d discordStub) waitRuns(t *testing.T, n int) []discordRun {
	t.Helper()
	var runs []discordRun
	if err := waitFor(func() bool { runs = d.runs(t); return len(runs) >= n }); err != nil {
		t.Fatalf("Discord opened %d times, want %d: %+v", len(runs), n, runs)
	}
	return runs
}

// assertTunneled checks the run opened inside the client's namespace and reached the gateway
// from a lease address, so only through the tunnel.
func assertTunneled(t *testing.T, run discordRun) {
	t.Helper()
	if run.ns != clientNetns {
		t.Fatalf("Discord opened in namespace %q, want %q", run.ns, clientNetns)
	}
	if !isLeaseAddress(run.source) {
		t.Fatalf("the gateway saw Discord come from %q, want a lease address in %s", run.source, serverSubnet)
	}
}

// assertOutside checks the run opened on the host's network.
func assertOutside(t *testing.T, run discordRun) {
	t.Helper()
	if run.ns != "" || run.source != serverAddr {
		t.Fatalf("Discord opened in namespace %q, seen from %q; want the host's network", run.ns, run.source)
	}
}
