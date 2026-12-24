package serviceinstall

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
	scm     *fakeSCM
	in      *Installer
	answers bool
	// version is the release the service answers with.
	version string
}

// newWorld is a machine with the services installed, and shade.exe downloaded.
func newWorld(t *testing.T, installed ...string) *world {
	t.Helper()
	dir := t.TempDir()
	w := &world{scm: newSCM(installed...), answers: true, version: "v2.1.0"}
	w.in = &Installer{
		SCM: w.scm, Version: "v2.1.0", Wait: 50 * time.Millisecond,
		Service: Service{Name: "shade", Exe: filepath.Join(dir, "Shade", "shade.exe"), DisplayName: "Shade"},
		Source:  filepath.Join(dir, "Downloads", "shade.exe"),
		Answers: func() (string, bool) { return w.version, w.answers && w.scm.running["shade"] },
	}
	write(t, w.in.Source, "new binary")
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

func TestInstallRegistersAndStartsTheService(t *testing.T) {
	w := newWorld(t)
	if err := w.in.Install(false); err != nil {
		t.Fatal(err)
	}
	if want := []string{"create shade", "start shade"}; !slices.Equal(w.scm.calls, want) {
		t.Errorf("calls = %v", w.scm.calls)
	}
	if got, _ := os.ReadFile(w.in.Service.Exe); string(got) != "new binary" {
		t.Errorf("binary = %q", got)
	}
	if got := w.scm.services["shade"]; got != w.in.Service {
		t.Errorf("shade = %+v", got)
	}
}

func TestReinstallRestartsTheServiceWithTheNewBinary(t *testing.T) {
	w := newWorld(t, "shade")
	write(t, w.in.Service.Exe, "old binary")
	if err := w.in.Install(false); err != nil {
		t.Fatal(err)
	}
	if want := []string{"stop shade", "start shade"}; !slices.Equal(w.scm.calls, want) {
		t.Errorf("calls = %v", w.scm.calls)
	}
	if got, _ := os.ReadFile(w.in.Service.Exe); string(got) != "new binary" {
		t.Errorf("binary = %q", got)
	}
}

func TestInstallRemovesTheV1ServiceFirst(t *testing.T) {
	w := newWorld(t, "govpn")
	if err := w.in.Install(false); err != nil {
		t.Fatal(err)
	}
	if want := []string{"stop govpn", "delete govpn", "create shade", "start shade"}; !slices.Equal(w.scm.calls, want) {
		t.Errorf("calls = %v, want %v", w.scm.calls, want)
	}

	w = newWorld(t, "govpn")
	w.scm.failOn = "delete govpn"
	if err := w.in.Install(false); err == nil || w.scm.Exists("shade") {
		t.Errorf("Install with a v1 service that can't go = %v, shade registered %v; want an error and no service", err, w.scm.Exists("shade"))
	}
}

// The person opened shade.exe twice, or ran the installer meanwhile: the install starts from
// whatever the other left when its lock came free, by finishing or by dying.
func TestInstallAfterWaitingForAnotherProcess(t *testing.T) {
	for name, c := range map[string]struct {
		services []string
		stopped  bool
		version  string
		want     []string
	}{
		"it finished":                  {services: []string{"shade"}, version: "v2.1.0"},
		"it died before shade started": {services: []string{"shade"}, stopped: true, want: []string{"stop shade", "start shade"}},
		"it failed and undid shade":    {want: []string{"create shade", "start shade"}},
		"it installed another release": {services: []string{"shade"}, version: "v2.0.0", want: []string{"stop shade", "start shade"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, c.services...)
			w.scm.running["shade"] = w.scm.Exists("shade") && !c.stopped
			w.version = c.version
			if err := w.in.Install(true); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(w.scm.calls, c.want) {
				t.Errorf("calls = %q, want %q", w.scm.calls, c.want)
			}
			if !w.scm.running["shade"] {
				t.Errorf("services = %v, running = %v", w.scm.services, w.scm.running)
			}
		})
	}
}

func TestAFailedFirstInstallLeavesNothing(t *testing.T) {
	for name, breakIt := range map[string]func(w *world){
		"create fails":          func(w *world) { w.scm.failOn = "create shade" },
		"start fails":           func(w *world) { w.scm.failOn = "start shade" },
		"service never answers": func(w *world) { w.answers = false },
		"copy fails":            func(w *world) { w.in.Source += ".missing" },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			breakIt(w)
			if err := w.in.Install(false); err == nil {
				t.Fatal("Install succeeded")
			}
			if w.scm.Exists("shade") || w.scm.running["shade"] {
				t.Errorf("services = %v, running = %v", w.scm.services, w.scm.running)
			}
			if _, err := os.Stat(filepath.Dir(w.in.Service.Exe)); !os.IsNotExist(err) {
				t.Error("new folder left behind")
			}
		})
	}
}

func TestAFailedReinstallKeepsTheService(t *testing.T) {
	for _, step := range []string{"stop shade", "start shade"} {
		t.Run(step, func(t *testing.T) {
			w := newWorld(t, "shade")
			w.scm.failOn = step
			if err := w.in.Install(false); err == nil {
				t.Fatal("Install succeeded")
			}
			if !w.scm.Exists("shade") || slices.Contains(w.scm.calls, "delete shade") {
				t.Errorf("calls = %v", w.scm.calls)
			}
			if _, err := os.Stat(w.in.Service.Exe); err != nil {
				t.Errorf("binary removed: %v", err)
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

func TestExeOfAServiceCommandLine(t *testing.T) {
	for command, want := range map[string]string{
		`"C:\Program Files\Shade\shade.exe" service`: `C:\Program Files\Shade\shade.exe`,
		`C:\Users\bia\Downloads\shade.exe service`:   `C:\Users\bia\Downloads\shade.exe`,
	} {
		if got := exeOf(command); got != want {
			t.Errorf("exeOf(%q) = %q", command, got)
		}
	}
}
