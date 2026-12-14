//go:build linux && !android

package service

import (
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
	uid     int
	sockets []string
}

// socketsIn puts a socket in each folder of systemd's RUNTIME_DIRECTORY: the
// unit lists its own /run folder first and then the ones from before the
// rename (docs/legacy.md), whichever names the unit has.
func socketsIn(runtimeDirectory string) []string {
	var sockets []string
	for _, dir := range strings.Split(runtimeDirectory, ":") {
		if dir != "" {
			sockets = append(sockets, filepath.Join(dir, "control.sock"))
		}
	}
	return sockets
}

// listen opens the Unix sockets, letting in root and opts.User.
func listen(opts *Options) (net.Listener, gate, error) {
	sockets := []string{opts.Socket}
	if opts.Socket == "" {
		sockets = socketsIn(os.Getenv("RUNTIME_DIRECTORY"))
		if len(sockets) == 0 {
			sockets = []string{control.SocketPath}
		}
	}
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

	var lns []net.Listener
	for _, socket := range sockets {
		_ = os.Remove(socket)
		ln, err := net.Listen("unix", socket)
		if err != nil {
			for _, open := range lns {
				_ = open.Close()
			}
			return nil, nil, fmt.Errorf("abrindo %s: %w", socket, err)
		}
		// Anyone may connect; acceptable checks who, by the socket's credentials.
		_ = os.Chmod(socket, 0o666)
		lns = append(lns, ln)
	}
	return joinListeners(lns), &unixGate{uid: uid, sockets: sockets}, nil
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
	for _, socket := range g.sockets {
		_ = os.Remove(socket)
	}
}
