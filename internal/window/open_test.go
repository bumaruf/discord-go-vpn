//go:build linux && !android

package window

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

// fakeLoader stands for the window's executable in memory. checkErr is what the
// dynamic loader says on a machine without the libraries: glibc's ld.so stops
// at the first one it can't find. A real Exec returns only when it failed.
type fakeLoader struct {
	checkErr error
	execErr  error
	execArgs []string
	execEnv  []string
	execed   bool
}

func (f *fakeLoader) Check() error { return f.checkErr }

func (f *fakeLoader) Exec(args, env []string) error {
	f.execed = true
	f.execArgs = args
	f.execEnv = env
	return f.execErr
}

type notification struct{ summary, body string }

func open(t *testing.T, l *fakeLoader, osRelease string, args []string) (int, string, []notification) {
	t.Helper()
	var stderr bytes.Buffer
	var sent []notification
	code := Opener{
		Loader:     l,
		Executable: "/opt/shade/shade",
		Env:        []string{"HOME=/home/ana", ExecutableEnv + "=/old/shade", "DISPLAY=:0"},
		OSRelease:  osRelease,
		Notify: func(summary, body string) error {
			sent = append(sent, notification{summary, body})
			return nil
		},
		Stderr: &stderr,
	}.Open(args)
	return code, stderr.String(), sent
}

var missingWebKit = &MissingLibraryError{Library: "libwebkitgtk-6.0.so.4"}

func TestWithWebKitTheWindowRunsWithTheSameArguments(t *testing.T) {
	l := &fakeLoader{}
	_, _, sent := open(t, l, ubuntu, []string{HiddenFlag, "shade://room/K7Q4MX"})

	if !l.execed {
		t.Fatal("the window did not run")
	}
	if !slices.Equal(l.execArgs, []string{HiddenFlag, "shade://room/K7Q4MX"}) {
		t.Errorf("window args = %q", l.execArgs)
	}
	if len(sent) != 0 {
		t.Errorf("a notification went out while the window opens: %v", sent)
	}
}

func TestTheWindowKnowsTheFileThatRanIt(t *testing.T) {
	l := &fakeLoader{}
	open(t, l, ubuntu, nil)

	var got []string
	for _, kv := range l.execEnv {
		if strings.HasPrefix(kv, ExecutableEnv+"=") {
			got = append(got, kv)
		}
	}
	if !slices.Equal(got, []string{ExecutableEnv + "=/opt/shade/shade"}) {
		t.Errorf("%s in the window's environment = %q, want only this file", ExecutableEnv, got)
	}
	if !slices.Contains(l.execEnv, "DISPLAY=:0") {
		t.Errorf("the window lost the session's environment: %q", l.execEnv)
	}
}

func TestWithoutWebKitThePersonLearnsWhichPackageToInstall(t *testing.T) {
	for _, tc := range []struct {
		name      string
		osRelease string
		command   string
		pkg       string
	}{
		{"Ubuntu", ubuntu, "sudo apt install libwebkitgtk-6.0-4", "libwebkitgtk-6.0-4"},
		{"Linux Mint, like Ubuntu", mint, "sudo apt install libwebkitgtk-6.0-4", "libwebkitgtk-6.0-4"},
		{"Debian", "ID=debian\n", "sudo apt install libwebkitgtk-6.0-4", "libwebkitgtk-6.0-4"},
		{"Fedora", fedora, "sudo dnf install webkitgtk6.0", "webkitgtk6.0"},
		{"Arch", "ID=arch\n", "sudo pacman -S webkitgtk-6.0", "webkitgtk-6.0"},
		{"Manjaro, like Arch", "ID=manjaro\nID_LIKE=arch\n", "sudo pacman -S webkitgtk-6.0", "webkitgtk-6.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := &fakeLoader{checkErr: missingWebKit}
			code, stderr, sent := open(t, l, tc.osRelease, nil)

			if l.execed {
				t.Fatal("the window ran without its libraries")
			}
			if code == 0 {
				t.Error("exit code 0 without a window")
			}
			if !strings.Contains(stderr, tc.command) {
				t.Errorf("the terminal lacks %q:\n%s", tc.command, stderr)
			}
			if !strings.Contains(stderr, "libwebkitgtk-6.0.so.4") {
				t.Errorf("the terminal lacks what the loader missed:\n%s", stderr)
			}
			if len(sent) != 1 || !strings.Contains(sent[0].body, tc.pkg) {
				t.Errorf("notification = %v, want one naming %s", sent, tc.pkg)
			}
		})
	}
}

func TestOnAnUnknownDistributionEveryPackageIsNamed(t *testing.T) {
	_, stderr, sent := open(t, &fakeLoader{checkErr: missingWebKit}, "ID=gentoo\n", nil)

	for _, pkg := range []string{"libwebkitgtk-6.0-4", "webkitgtk6.0", "webkitgtk-6.0"} {
		if !strings.Contains(stderr, pkg) {
			t.Errorf("the terminal lacks %s:\n%s", pkg, stderr)
		}
		if len(sent) != 1 || !strings.Contains(sent[0].body, pkg) {
			t.Errorf("notification = %v, want one naming %s", sent, pkg)
		}
	}
}

// glibc older than the build machine's: the libraries are there, but not the
// versions the window links, and installing WebKitGTK would not help.
func TestAWindowThatCantRunForAnotherReasonIsNotBlamedOnWebKit(t *testing.T) {
	versionMismatch := errors.New("/lib/x86_64-linux-gnu/libc.so.6: version `GLIBC_2.39' not found")
	l := &fakeLoader{checkErr: versionMismatch}
	code, stderr, sent := open(t, l, ubuntu, nil)

	if l.execed || code == 0 {
		t.Fatalf("ran %v, code %d", l.execed, code)
	}
	if strings.Contains(stderr, "libwebkitgtk-6.0-4") || !strings.Contains(stderr, "GLIBC_2.39") {
		t.Errorf("terminal:\n%s", stderr)
	}
	if len(sent) != 1 || strings.Contains(sent[0].body, "libwebkitgtk-6.0-4") {
		t.Errorf("notification = %v, want one that doesn't name the package", sent)
	}
}

func TestAWindowThatFailsToRunIsReported(t *testing.T) {
	l := &fakeLoader{execErr: errors.New("permission denied")}
	code, stderr, sent := open(t, l, ubuntu, nil)

	if code == 0 || !strings.Contains(stderr, "Não consegui abrir a janela do Shade: permission denied") {
		t.Errorf("code %d, terminal:\n%s", code, stderr)
	}
	if len(sent) != 1 {
		t.Errorf("notifications = %v, want one: opened from the menu, nobody sees the terminal", sent)
	}
}

func TestANotificationThatFailsStillLeavesTheTerminalNotice(t *testing.T) {
	var stderr bytes.Buffer
	code := Opener{
		Loader:    &fakeLoader{checkErr: missingWebKit},
		OSRelease: ubuntu,
		Notify:    func(string, string) error { return errors.New("no session bus") },
		Stderr:    &stderr,
	}.Open(nil)

	if code == 0 || !strings.Contains(stderr.String(), "libwebkitgtk-6.0-4") {
		t.Errorf("code %d, terminal:\n%s", code, stderr.String())
	}
}

// From the distributions' own /etc/os-release.
const (
	ubuntu = `PRETTY_NAME="Ubuntu 24.04.1 LTS"
NAME="Ubuntu"
VERSION_ID="24.04"
ID=ubuntu
ID_LIKE=debian
`
	mint = `NAME="Linux Mint"
ID=linuxmint
ID_LIKE="ubuntu debian"
`
	fedora = `NAME="Fedora Linux"
VERSION_ID=41
ID=fedora
`
)

// The install runs as root, outside the session, and only tells what is
// missing: the service is installed either way.
func TestTheInstallLearnsWhichPackageTheWindowLacks(t *testing.T) {
	hint, lacking := InstallHint(&fakeLoader{checkErr: missingWebKit}, fedora)
	if !lacking || !strings.Contains(hint, "sudo dnf install webkitgtk6.0") {
		t.Errorf("hint = %q, %v", hint, lacking)
	}
	if hint, lacking := InstallHint(&fakeLoader{}, fedora); lacking {
		t.Errorf("with WebKitGTK 6: hint = %q", hint)
	}
	glibc := errors.New("/lib/x86_64-linux-gnu/libc.so.6: version `GLIBC_2.39' not found")
	if hint, lacking := InstallHint(&fakeLoader{checkErr: glibc}, fedora); lacking {
		t.Errorf("a glibc too old is blamed on WebKit: %q", hint)
	}
}
