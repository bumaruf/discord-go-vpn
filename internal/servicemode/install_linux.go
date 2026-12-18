//go:build linux && !android

package servicemode

import (
	_ "embed"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/sysinstall"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// Installer is the Linux install on this machine, which the service migrates
// at its start and "shade system" runs.
func Installer() *sysinstall.Installer {
	return &sysinstall.Installer{
		Root: "/", Systemd: systemctl{}, Answers: serviceAnswers,
		Wait: 20 * time.Second, Version: update.Version, Icon: MenuIcon(), Refresh: refreshDesktop,
	}
}

//go:embed icon.png
var menuIconPNG []byte

// MenuIcon is the menu entry's icon, so the installer ships no image.
func MenuIcon() []byte { return menuIconPNG }

// refreshDesktop rebuilds the caches menus read, so the entries' link schemes
// and icon take effect.
func refreshDesktop() {
	_ = exec.Command("update-desktop-database", "-q", filepath.Dir(sysinstall.Current().AppEntry)).Run()
	_ = exec.Command("gtk-update-icon-cache", "-q", "/usr/share/icons/hicolor").Run()
}

// serviceAnswers reports whether the current install's service says hello.
func serviceAnswers() bool {
	conn, err := control.DialPath(control.SocketPath)
	if err != nil {
		return false
	}
	defer conn.Close()
	var ev control.Event
	return conn.Receive(&ev) == nil && ev.Hello != nil
}

type systemctl struct{}

func (systemctl) run(args ...string) error {
	if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl %s falhou: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
	}
	return nil
}

func (s systemctl) Reload() error             { return s.run("daemon-reload") }
func (s systemctl) Enable(unit string) error  { return s.run("enable", unit) }
func (s systemctl) Disable(unit string) error { return s.run("disable", unit) }
func (s systemctl) Start(unit string) error   { return s.run("start", unit) }
func (s systemctl) Restart(unit string) error { return s.run("restart", unit) }
func (s systemctl) Stop(unit string) error    { return s.run("stop", unit) }
