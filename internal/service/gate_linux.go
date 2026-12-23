//go:build linux && !android

package service

import (
	"cmp"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/bumaruf/discord-go-vpn/internal/control"
)

// sessionEnv is what a client may set of the desktop session: the variables
// graphicalEnv in internal/discord hands Discord.
var sessionEnv = []string{"DISPLAY", "XAUTHORITY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "XDG_SESSION_TYPE", "DBUS_SESSION_BUS_ADDRESS", "LANG"}

type unixGate struct {
	uid    int
	socket string
}

// listen opens the Unix socket, letting in root and opts.User.
func listen(opts *Options) (net.Listener, gate, error) {
	socket := cmp.Or(opts.Socket, socketIn(os.Getenv("RUNTIME_DIRECTORY")))
	u, err := user.Lookup(opts.User)
	if err != nil {
		return nil, nil, fmt.Errorf("o usuário %q não existe: %w", opts.User, err)
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return nil, nil, fmt.Errorf("uid %q de %s: %w", u.Uid, opts.User, err)
	}

	// internal/discord and osuser act for the person who invoked sudo; the
	// service stands in for that.
	_ = os.Setenv("SUDO_USER", u.Username)
	_ = os.Setenv("SUDO_UID", u.Uid)

	_ = os.Remove(socket)
	ln, err := net.Listen("unix", socket)
	if err != nil {
		return nil, nil, fmt.Errorf("abrindo %s: %w", socket, err)
	}
	// Anyone may connect; acceptable checks who, by the socket's credentials.
	_ = os.Chmod(socket, 0o666)
	return ln, &unixGate{uid: uid, socket: socket}, nil
}

// socketIn is the socket in the unit's own folder, the first of its RuntimeDirectory: v2.0.0's
// unit lists another after it.
func socketIn(runtimeDirectory string) string {
	dir, _, _ := strings.Cut(runtimeDirectory, ":")
	if dir == "" {
		return control.SocketPath
	}
	return filepath.Join(dir, "control.sock")
}

// acceptable lets in root and the owner.
func (g *unixGate) acceptable(c net.Conn) bool {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return false
	}
	var cred *unix.Ucred
	_ = raw.Control(func(fd uintptr) {
		cred, err = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	})
	return err == nil && cred != nil && (cred.Uid == 0 || int(cred.Uid) == g.uid)
}

func (g *unixGate) useSession(env map[string]string) {
	for _, name := range sessionEnv {
		if v, ok := env[name]; ok {
			_ = os.Setenv(name, v)
		}
	}
}

func (g *unixGate) cleanup() {
	_ = os.Remove(g.socket)
}
