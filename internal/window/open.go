package window

import (
	"fmt"
	"io"
	"strings"
)

// Loader is the window's executable, ready to run.
type Loader interface {
	// Check returns what the dynamic loader misses of the libraries the window links.
	Check() error
	// Exec replaces this process with the window; it returns only when that failed.
	Exec(args, env []string) error
}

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

// Open runs the window with args and returns only when it didn't run.
func (o Opener) Open(args []string) int {
	if err := o.Loader.Check(); err != nil {
		n := webkitNotice(o.OSRelease)
		fmt.Fprintf(o.Stderr, "%s\n%s\n(%v)\n", n.summary, n.terminal, err)
		_ = o.Notify(n.summary, n.body)
		return 1
	}
	err := o.Loader.Exec(args, withEnv(o.Env, ExecutableEnv, o.Executable))
	fmt.Fprintln(o.Stderr, "não consegui abrir a janela do Shade:", err)
	return 1
}

// withEnv sets key in env, dropping the value it had: the first one wins.
func withEnv(env []string, key, value string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, key+"=") {
			out = append(out, kv)
		}
	}
	return append(out, key+"="+value)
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
