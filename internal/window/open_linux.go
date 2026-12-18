//go:build linux && !android

package window

import (
	"bytes"
	"debug/elf"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

// Open is Opener.Open with the window's executable in memory.
func Open(windowExe []byte, args []string) int {
	o := Opener{Env: os.Environ(), OSRelease: osRelease(), Notify: notify, Stderr: os.Stderr}
	var err error
	if o.Executable, err = os.Executable(); err != nil {
		return o.fail(err)
	}
	if o.Loader, err = load(windowExe); err != nil {
		return o.fail(err)
	}
	return o.Open(args)
}

// InstallHintFor is InstallHint for the window's executable on this machine.
func InstallHintFor(windowExe []byte) (string, bool) {
	l, err := load(windowExe)
	if err != nil {
		return "", false
	}
	defer l.file.Close()
	return InstallHint(l, osRelease())
}

func osRelease() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		data, _ = os.ReadFile("/usr/lib/os-release")
	}
	return string(data)
}

// memLoader is the window's executable in a memfd, which no disk or noexec
// mount gets in the way of.
type memLoader struct {
	file *os.File
	// interp is the dynamic loader the window names (PT_INTERP).
	interp string
}

func load(exe []byte) (*memLoader, error) {
	if len(exe) == 0 {
		return nil, errors.New("esta build não traz a janela")
	}
	interp, err := interpreter(exe)
	if err != nil {
		return nil, err
	}
	// MFD_EXEC keeps the memfd executable where vm.memfd_noexec=1 seals the
	// others; kernels before 6.3 refuse the flag.
	fd, err := unix.MemfdCreate(processName, unix.MFD_CLOEXEC|unix.MFD_EXEC)
	if errors.Is(err, unix.EINVAL) {
		fd, err = unix.MemfdCreate(processName, unix.MFD_CLOEXEC)
	}
	if err != nil {
		return nil, fmt.Errorf("memfd_create: %w", err)
	}
	f := os.NewFile(uintptr(fd), processName)
	if _, err := f.Write(exe); err != nil {
		f.Close()
		return nil, err
	}
	return &memLoader{file: f, interp: interp}, nil
}

func interpreter(exe []byte) (string, error) {
	f, err := elf.NewFile(bytes.NewReader(exe))
	if err != nil {
		return "", fmt.Errorf("a janela embutida não é um executável: %w", err)
	}
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP {
			b := make([]byte, p.Filesz)
			if _, err := p.ReadAt(b, 0); err != nil {
				return "", err
			}
			return strings.TrimRight(string(b), "\x00"), nil
		}
	}
	return "", errors.New("a janela embutida não tem um carregador dinâmico")
}

// Check asks the window's own dynamic loader to resolve its libraries without
// running it. It stops at the first library missing, with status 127, but only
// reports a symbol version missing, as from an older glibc, and exits 0.
func (m *memLoader) Check() error {
	cmd := exec.Command(m.interp, "--list", "/proc/self/fd/3")
	cmd.ExtraFiles = []*os.File{m.file}
	out, err := cmd.CombinedOutput()
	msg := strings.TrimSpace(string(out))
	// "<path>: error while loading shared libraries: <library>: <reason>"
	if _, missing, ok := strings.Cut(msg, "shared libraries: "); ok {
		lib, _, _ := strings.Cut(missing, ":")
		return &MissingLibraryError{Library: lib}
	}
	for _, line := range strings.Split(msg, "\n") {
		if strings.Contains(line, "not found") {
			return errors.New(strings.TrimSpace(line))
		}
	}
	if err != nil && msg != "" {
		return errors.New(msg)
	}
	return err
}

func (m *memLoader) Exec(args, env []string) error {
	path := fmt.Sprintf("/proc/self/fd/%d", m.file.Fd())
	return unix.Exec(path, append([]string{os.Args[0]}, args...), env)
}

// notify shows a desktop notification through the session bus, which any
// desktop with a notification area answers.
func notify(summary, body string) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications").Call(
		"org.freedesktop.Notifications.Notify", 0,
		"Shade", uint32(0), "dialog-warning", summary, body,
		[]string{}, map[string]dbus.Variant{}, int32(-1),
	).Err
}
