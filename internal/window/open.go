//go:build linux && !android

package window

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/desktop"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
)

// Wanted reports whether args, os.Args[1:], open the window: none, as the menu
// entry does, HiddenFlag, or the app's links.
func Wanted(args []string) bool {
	for _, a := range args {
		if a != HiddenFlag && !desktop.IsAppLink(a) {
			return false
		}
	}
	return true
}

// Loader is the window's executable, ready to run.
type Loader interface {
	// Check returns why the dynamic loader can't start the window: a
	// *MissingLibraryError when it lacks one of the libraries the window links.
	Check() error
	// Exec replaces this process with the window; it returns only when that failed.
	Exec(args, env []string) error
}

// MissingLibraryError is a library the window links that this machine lacks.
type MissingLibraryError struct{ Library string }

func (e *MissingLibraryError) Error() string { return "falta " + e.Library }

// Opener opens the window, or says what to install when it can't.
type Opener struct {
	Loader Loader
	// Executable is the shade file, which the window gets in ExecutableEnv.
	Executable string
	Env        []string
	OSRelease  string // /etc/os-release, which picks the package to name
	Notify     func(summary, body string) error
	Stderr     io.Writer
}

// Open runs the window with args in this process's place.
func (o Opener) Open(args []string) int {
	err := o.Loader.Check()
	if n, missing, ok := lacking(err, o.OSRelease); ok {
		fmt.Fprintf(o.Stderr, "%s\n%s\n(%s)\n", n.summary, n.terminal, missing)
		_ = o.Notify(n.summary, n.body)
		return 1
	}
	if err != nil {
		return o.fail(err)
	}
	if err := o.Loader.Exec(args, WithEnv(o.Env, ExecutableEnv+"="+o.Executable)); err != nil {
		return o.fail(err)
	}
	return 0
}

// InstallHint says what to install when l can't start for want of a library
// it links: the install tells it, since the service starts without the window.
func InstallHint(l Loader, osRelease string) (string, bool) {
	n, _, ok := lacking(l.Check(), osRelease)
	if !ok {
		return "", false
	}
	return n.summary + ". " + n.terminal, true
}

// lacking is the notice for a check that failed for want of a library.
func lacking(checkErr error, osRelease string) (notice, *MissingLibraryError, bool) {
	var missing *MissingLibraryError
	if !errors.As(checkErr, &missing) {
		return notice{}, nil, false
	}
	return webkitNotice(osRelease), missing, true
}

// fail tells why the window didn't open, also in a notification: opened from
// the menu, nobody sees the terminal.
func (o Opener) fail(err error) int {
	const summary = "Não consegui abrir a janela do Shade"
	detail := errtext.Translate(err)
	fmt.Fprintf(o.Stderr, "%s: %s\n", summary, detail)
	_ = o.Notify(summary, detail)
	return 1
}

// WithEnv sets each key=value of set in env, dropping the values it had: the first one wins.
func WithEnv(env []string, set ...string) []string {
	out := make([]string, 0, len(env)+len(set))
	for _, kv := range env {
		if !slices.ContainsFunc(set, func(s string) bool { return envKey(s) == envKey(kv) }) {
			out = append(out, kv)
		}
	}
	return append(out, set...)
}

func envKey(kv string) string {
	key, _, _ := strings.Cut(kv, "=")
	return key
}

type notice struct{ summary, terminal, body string }

// webkitPackage is WebKitGTK 6's package in one family of distributions,
// told by the ID or ID_LIKE of os-release.
type webkitPackage struct {
	id      string
	name    string
	command string
	family  string
}

var webkitPackages = []webkitPackage{
	{"debian", "libwebkitgtk-6.0-4", "sudo apt install libwebkitgtk-6.0-4", "Debian e Ubuntu"},
	{"fedora", "webkitgtk6.0", "sudo dnf install webkitgtk6.0", "Fedora"},
	{"arch", "webkitgtk-6.0", "sudo pacman -S webkitgtk-6.0", "Arch"},
}

func webkitNotice(osRelease string) notice {
	const summary = "O Shade precisa do WebKitGTK 6 para abrir a janela"
	ids := osReleaseIDs(osRelease)
	for _, p := range webkitPackages {
		if ids[p.id] {
			return notice{
				summary:  summary,
				terminal: "Instale com: " + p.command,
				body:     "Instale o pacote " + p.name + " e abra o Shade de novo.",
			}
		}
	}
	var each []string
	for _, p := range webkitPackages {
		each = append(each, p.name+" ("+p.family+")")
	}
	install := "Instale o pacote do WebKitGTK 6 da sua distribuição: " +
		strings.Join(each[:len(each)-1], ", ") + " ou " + each[len(each)-1] + "."
	return notice{summary: summary, terminal: install, body: install}
}

// osReleaseIDs returns the distribution's ID and those of ID_LIKE.
func osReleaseIDs(osRelease string) map[string]bool {
	ids := map[string]bool{}
	for _, line := range strings.Split(osRelease, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || (key != "ID" && key != "ID_LIKE") {
			continue
		}
		for _, id := range strings.Fields(strings.Trim(value, `"'`)) {
			ids[id] = true
		}
	}
	return ids
}
