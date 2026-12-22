package servicemove

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type fakeSCM struct {
	services map[string]Service
	running  map[string]bool
	calls    []string
	failOn   string
}

func newSCM(installed ...string) *fakeSCM {
	f := &fakeSCM{services: map[string]Service{}, running: map[string]bool{}}
	for _, n := range installed {
		f.services[n] = Service{Name: n}
		f.running[n] = true
	}
	return f
}

func (f *fakeSCM) do(call string) error {
	f.calls = append(f.calls, call)
	if call == f.failOn {
		return errors.New("failed: " + call)
	}
	return nil
}

func (f *fakeSCM) Exists(name string) bool { _, ok := f.services[name]; return ok }

func (f *fakeSCM) Create(s Service) error {
	if err := f.do("create " + s.Name); err != nil {
		return err
	}
	f.services[s.Name] = s
	return nil
}

func (f *fakeSCM) Start(name string) error {
	if err := f.do("start " + name); err != nil {
		return err
	}
	f.running[name] = true
	return nil
}

func (f *fakeSCM) Stop(name string) error {
	if err := f.do("stop " + name); err != nil {
		return err
	}
	f.running[name] = false
	return nil
}

func (f *fakeSCM) Delete(name string) error {
	if err := f.do("delete " + name); err != nil {
		return err
	}
	delete(f.services, name)
	return nil
}

type world struct {
	dir     string
	scm     *fakeSCM
	mover   *Mover
	answers bool
	// version is the release shade answers with.
	version string
	plan    Plan
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{dir: t.TempDir(), scm: newSCM("govpn"), answers: true, version: "v2.1.0"}
	w.mover = &Mover{
		SCM: w.scm, Version: "v2.1.0", Wait: 50 * time.Millisecond,
		Answers: func() (string, bool) { return w.version, w.answers && w.scm.running["shade"] },
	}
	old := filepath.Join(w.dir, "Go VPN", "govpn.exe")
	write(t, old, "new binary")
	w.plan = Plan{
		From:    "govpn",
		FromDir: filepath.Dir(old),
		To:      Service{Name: "shade", Exe: filepath.Join(w.dir, "Shade", "shade.exe"), DisplayName: "Shade"},
		Source:  old,
		Marker:  filepath.Join(w.dir, "Go VPN", "shade-migration-failed"),
	}
	return w
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestMoveSwapsTheServiceOnceTheNewOneAnswers(t *testing.T) {
	w := newWorld(t)
	moved, err := w.mover.Move(w.plan)
	if err != nil || !moved {
		t.Fatalf("Move = %v, %v", moved, err)
	}
	if got, _ := os.ReadFile(w.plan.To.Exe); string(got) != "new binary" {
		t.Errorf("new binary = %q", got)
	}
	want := []string{"create shade", "start shade", "delete govpn"}
	if !slices.Equal(w.scm.calls, want) {
		t.Errorf("calls = %v", w.scm.calls)
	}
	if w.scm.services["shade"].Exe != w.plan.To.Exe || w.scm.services["shade"].DisplayName != "Shade" {
		t.Errorf("shade = %+v", w.scm.services["shade"])
	}
}

func TestFailedMoveKeepsTheOldService(t *testing.T) {
	cases := map[string]func(w *world){
		"create fails":          func(w *world) { w.scm.failOn = "create shade" },
		"start fails":           func(w *world) { w.scm.failOn = "start shade" },
		"service never answers": func(w *world) { w.answers = false },
		"copy fails":            func(w *world) { w.plan.Source = filepath.Join(w.dir, "missing.exe") },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			breakIt(w)
			moved, err := w.mover.Move(w.plan)
			if err == nil || moved {
				t.Fatalf("Move = %v, %v", moved, err)
			}
			if !w.scm.Exists("govpn") || w.scm.Exists("shade") || w.scm.running["shade"] {
				t.Errorf("services = %v, running = %v", w.scm.services, w.scm.running)
			}
			if slices.Contains(w.scm.calls, "delete govpn") || slices.Contains(w.scm.calls, "stop govpn") {
				t.Errorf("touched the old service: %v", w.scm.calls)
			}
			if _, err := os.Stat(filepath.Dir(w.plan.To.Exe)); !os.IsNotExist(err) {
				t.Error("new folder left behind")
			}
			w.scm.calls = nil
			if moved, err := w.mover.Move(w.plan); moved || err != nil || len(w.scm.calls) != 0 {
				t.Errorf("retried in the same version: %v, %v, %v", moved, err, w.scm.calls)
			}
			w.mover.Version = "v2.1.1"
			w.scm.failOn, w.answers, w.plan.Source = "", true, filepath.Join(w.dir, "Go VPN", "govpn.exe")
			if moved, err := w.mover.Move(w.plan); !moved || err != nil {
				t.Errorf("next version: %v, %v", moved, err)
			}
		})
	}
}

func TestMoveDoesNothingWithoutTheOldServiceOrInDev(t *testing.T) {
	w := newWorld(t)
	w.scm = newSCM()
	w.mover.SCM = w.scm
	if moved, err := w.mover.Move(w.plan); moved || err != nil || len(w.scm.calls) != 0 {
		t.Errorf("without govpn: %v, %v, %v", moved, err, w.scm.calls)
	}
	w = newWorld(t)
	w.mover.Version = "dev"
	if moved, err := w.mover.Move(w.plan); moved || err != nil || len(w.scm.calls) != 0 {
		t.Errorf("dev: %v, %v, %v", moved, err, w.scm.calls)
	}
}

func TestInstallReplacesTheOldServiceOnlyOnceTheNewAnswers(t *testing.T) {
	w := newWorld(t)
	if err := w.mover.Install(w.plan, false); err != nil {
		t.Fatal(err)
	}
	// The old service, running this release, holds the new pipe too: it stops first.
	want := []string{"stop govpn", "create shade", "start shade", "delete govpn"}
	if !slices.Equal(w.scm.calls, want) {
		t.Errorf("calls = %v", w.scm.calls)
	}

	w = newWorld(t)
	w.answers = false
	if err := w.mover.Install(w.plan, false); err == nil {
		t.Fatal("Install succeeded")
	}
	if !w.scm.Exists("govpn") || !w.scm.running["govpn"] || w.scm.Exists("shade") {
		t.Errorf("services = %v, running = %v", w.scm.services, w.scm.running)
	}
	if _, err := os.Stat(filepath.Dir(w.plan.To.Exe)); !os.IsNotExist(err) {
		t.Error("new folder left behind")
	}
}

// The person opened govpn.exe, or ran the installer, while the old service moved: the install
// starts from whatever that move left when its lock came free, by finishing or by dying.
func TestInstallAfterWaitingForAnotherProcess(t *testing.T) {
	for name, c := range map[string]struct {
		services     []string
		shadeStopped bool
		version      string
		want         []string
	}{
		"the move finished": {
			services: []string{"shade"}, version: "v2.1.0",
		},
		"the move finished, with govpn still stopping": {
			services: []string{"govpn", "shade"}, version: "v2.1.0",
			want: []string{"stop govpn", "delete govpn"},
		},
		"it died before shade started": {
			services: []string{"govpn", "shade"}, shadeStopped: true,
			want: []string{"stop govpn", "stop shade", "start shade", "delete govpn"},
		},
		"it failed and undid shade": {
			services: []string{"govpn"},
			want:     []string{"stop govpn", "create shade", "start shade", "delete govpn"},
		},
		"it installed another release": {
			services: []string{"shade"}, version: "v2.0.0",
			want: []string{"stop shade", "start shade"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.scm = newSCM(c.services...)
			w.scm.running["shade"] = w.scm.Exists("shade") && !c.shadeStopped
			w.mover.SCM = w.scm
			w.version = c.version
			if err := w.mover.Install(w.plan, true); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(w.scm.calls, c.want) {
				t.Errorf("calls = %q, want %q", w.scm.calls, c.want)
			}
			if !w.scm.running["shade"] || w.scm.Exists("govpn") {
				t.Errorf("services = %v, running = %v", w.scm.services, w.scm.running)
			}
		})
	}
}

func TestCopyBinaryReplacesARunningOne(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "Downloads", "shade.exe"), filepath.Join(dir, "Shade", "shade.exe")
	write(t, src, "new")
	if err := CopyBinary(src, dst); err != nil {
		t.Fatal(err)
	}
	write(t, src, "newer")
	if err := CopyBinary(src, dst); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "newer" {
		t.Errorf("binary = %q", got)
	}
	if err := CopyBinary(dst, dst); err != nil {
		t.Errorf("copying onto itself: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(dst)); len(entries) != 1 {
		t.Errorf("the folder holds %d files, want only the binary", len(entries))
	}
}

func TestReinstallRestartsTheCurrentServiceWithTheNewBinary(t *testing.T) {
	w := newWorld(t)
	w.scm = newSCM("shade")
	w.mover.SCM = w.scm
	write(t, w.plan.To.Exe, "old binary")
	if err := w.mover.Install(w.plan, false); err != nil {
		t.Fatal(err)
	}
	if want := []string{"stop shade", "start shade"}; !slices.Equal(w.scm.calls, want) {
		t.Errorf("calls = %v", w.scm.calls)
	}
	if got, _ := os.ReadFile(w.plan.To.Exe); string(got) != "new binary" {
		t.Errorf("binary = %q", got)
	}
}

func TestFailedReinstallKeepsTheCurrentService(t *testing.T) {
	for _, step := range []string{"stop shade", "start shade"} {
		t.Run(step, func(t *testing.T) {
			w := newWorld(t)
			w.scm = newSCM("shade")
			w.scm.failOn = step
			w.mover.SCM = w.scm
			if err := w.mover.Install(w.plan, false); err == nil {
				t.Fatal("Install succeeded")
			}
			if !w.scm.Exists("shade") || slices.Contains(w.scm.calls, "delete shade") {
				t.Errorf("calls = %v", w.scm.calls)
			}
			if _, err := os.Stat(w.plan.To.Exe); err != nil {
				t.Errorf("binary removed: %v", err)
			}
		})
	}
}

func TestFailedInstallStartsTheOldServiceAgain(t *testing.T) {
	cases := map[string]func(w *world){
		"create fails":          func(w *world) { w.scm.failOn = "create shade" },
		"start fails":           func(w *world) { w.scm.failOn = "start shade" },
		"service never answers": func(w *world) { w.answers = false },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			breakIt(w)
			if err := w.mover.Install(w.plan, false); err == nil {
				t.Fatal("Install succeeded")
			}
			if !w.scm.Exists("govpn") || !w.scm.running["govpn"] || w.scm.Exists("shade") {
				t.Errorf("services = %v, running = %v", w.scm.services, w.scm.running)
			}
			if _, err := os.Stat(filepath.Dir(w.plan.To.Exe)); !os.IsNotExist(err) {
				t.Error("new folder left behind")
			}
		})
	}
}

func TestInstallTouchesNothingWhenTheOldServiceWontStopOrTheCopyFails(t *testing.T) {
	w := newWorld(t)
	w.scm.failOn = "stop govpn"
	if err := w.mover.Install(w.plan, false); err == nil {
		t.Fatal("Install succeeded")
	}
	if w.scm.Exists("shade") || !w.scm.running["govpn"] || slices.Contains(w.scm.calls, "create shade") {
		t.Errorf("calls = %v", w.scm.calls)
	}

	w = newWorld(t)
	w.plan.Source = filepath.Join(w.dir, "missing.exe")
	if err := w.mover.Install(w.plan, false); err == nil {
		t.Fatal("Install succeeded")
	}
	if len(w.scm.calls) != 0 {
		t.Errorf("calls = %v", w.scm.calls)
	}
	if _, err := os.Stat(filepath.Dir(w.plan.To.Exe)); !os.IsNotExist(err) {
		t.Error("new folder left behind")
	}
}

func TestFailedInstallReportsAnOldServiceThatWontStartAgain(t *testing.T) {
	w := newWorld(t)
	w.answers = false
	w.scm.failOn = "start govpn"
	err := w.mover.Install(w.plan, false)
	if err == nil || !strings.Contains(err.Error(), "start govpn") {
		t.Errorf("Install = %v", err)
	}
}

func TestInstallOverBothServices(t *testing.T) {
	w := newWorld(t)
	w.scm = newSCM("govpn", "shade")
	w.mover.SCM = w.scm
	if err := w.mover.Install(w.plan, false); err != nil {
		t.Fatal(err)
	}
	if want := []string{"stop govpn", "stop shade", "start shade", "delete govpn"}; !slices.Equal(w.scm.calls, want) {
		t.Errorf("calls = %v", w.scm.calls)
	}
}

func TestMoveFinishesAMoveCutShort(t *testing.T) {
	for name, c := range map[string]struct {
		shadeRunning bool
		want         []string
	}{
		"new service running": {true, []string{"delete govpn"}},
		"new service stopped": {false, []string{"start shade", "delete govpn"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.scm = newSCM("govpn", "shade")
			w.scm.running["shade"] = c.shadeRunning
			w.mover.SCM = w.scm
			write(t, w.plan.Marker, "v2.1.0\n")
			moved, err := w.mover.Move(w.plan)
			if !moved || err != nil {
				t.Fatalf("Move = %v, %v", moved, err)
			}
			if !slices.Equal(w.scm.calls, c.want) || !w.scm.Exists("shade") {
				t.Errorf("calls = %v", w.scm.calls)
			}
		})
	}

	w := newWorld(t)
	w.scm = newSCM("govpn", "shade")
	w.mover.SCM = w.scm
	w.answers = false
	if moved, err := w.mover.Move(w.plan); moved || err == nil {
		t.Errorf("Move = %v, %v", moved, err)
	}
	if !w.scm.Exists("shade") || !w.scm.Exists("govpn") {
		t.Errorf("services = %v", w.scm.services)
	}
}

func TestMoveWhoseDeleteFailedFinishesNextTime(t *testing.T) {
	w := newWorld(t)
	w.scm.failOn = "delete govpn"
	if moved, err := w.mover.Move(w.plan); !moved || err == nil {
		t.Fatalf("Move = %v, %v", moved, err)
	}
	w.scm.failOn, w.scm.calls = "", nil
	if moved, err := w.mover.Move(w.plan); !moved || err != nil {
		t.Fatalf("Move = %v, %v", moved, err)
	}
	if want := []string{"delete govpn"}; !slices.Equal(w.scm.calls, want) || !w.scm.Exists("shade") {
		t.Errorf("calls = %v", w.scm.calls)
	}
}

func TestRemoveLeftoversWaitsForTheOldServiceToGo(t *testing.T) {
	w := newWorld(t)
	w.mover.RemoveLeftovers(w.plan)
	if _, err := os.Stat(w.plan.FromDir); err != nil {
		t.Errorf("removed while govpn is registered: %v", err)
	}
	delete(w.scm.services, "govpn")
	w.mover.RemoveLeftovers(w.plan)
	if _, err := os.Stat(w.plan.FromDir); !os.IsNotExist(err) {
		t.Errorf("left behind: %v", err)
	}
}

func TestExeOfAServiceCommandLine(t *testing.T) {
	for command, want := range map[string]string{
		`"C:\Program Files\Shade\shade.exe" service`: `C:\Program Files\Shade\shade.exe`,
		`C:\Users\bia\Downloads\govpn.exe service`:   `C:\Users\bia\Downloads\govpn.exe`,
	} {
		if got := ExeOf(command); got != want {
			t.Errorf("ExeOf(%q) = %q", command, got)
		}
	}
}
