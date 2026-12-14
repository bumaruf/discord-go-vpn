package servicemove

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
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
	plan    Plan
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{dir: t.TempDir(), scm: newSCM("govpn"), answers: true}
	w.mover = &Mover{
		SCM: w.scm, Version: "v2.1.0", Wait: 50 * time.Millisecond,
		Answers: func() bool { return w.answers && w.scm.running["shade"] },
	}
	old := filepath.Join(w.dir, "Go VPN", "govpn.exe")
	write(t, old, "new binary")
	w.plan = Plan{
		From:   "govpn",
		To:     Service{Name: "shade", Exe: filepath.Join(w.dir, "Shade", "shade.exe"), DisplayName: "Shade"},
		Source: old,
		Marker: filepath.Join(w.dir, "Go VPN", "shade-migration-failed"),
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
	if err := w.mover.Install(w.plan); err != nil {
		t.Fatal(err)
	}
	// The old service, running this release, holds the new pipe too: it stops first.
	want := []string{"stop govpn", "create shade", "start shade", "delete govpn"}
	if !slices.Equal(w.scm.calls, want) {
		t.Errorf("calls = %v", w.scm.calls)
	}

	w = newWorld(t)
	w.answers = false
	if err := w.mover.Install(w.plan); err == nil {
		t.Fatal("Install succeeded")
	}
	if !w.scm.Exists("govpn") || !w.scm.running["govpn"] || w.scm.Exists("shade") {
		t.Errorf("services = %v, running = %v", w.scm.services, w.scm.running)
	}
	if _, err := os.Stat(filepath.Dir(w.plan.To.Exe)); !os.IsNotExist(err) {
		t.Error("new folder left behind")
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

func TestReinstallReplacesTheCurrentService(t *testing.T) {
	w := newWorld(t)
	w.scm = newSCM("shade")
	w.mover.SCM = w.scm
	if err := w.mover.Install(w.plan); err != nil {
		t.Fatal(err)
	}
	want := []string{"stop shade", "delete shade", "create shade", "start shade"}
	if !slices.Equal(w.scm.calls, want) {
		t.Errorf("calls = %v", w.scm.calls)
	}
}
