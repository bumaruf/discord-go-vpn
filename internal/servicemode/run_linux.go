//go:build linux && !android

package servicemode

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/service"
	"github.com/bumaruf/discord-go-vpn/internal/sysinstall"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// Run is what systemd runs; its output lands in the journal.
func Run(args []string) int {
	fs := flag.NewFlagSet(Command, flag.ExitOnError)
	owner := fs.String("user", "", "desktop user whose Discord the tunnel carries (required)")
	discordPath := fs.String("discord", "", "path to the Discord executable, when the search misses it")
	_ = fs.Parse(args)
	if *owner == "" {
		fmt.Fprintln(os.Stderr, "service: -user is required")
		return 2
	}

	migrateInstall()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()

	restart, err := service.Run(ctx, service.Options{
		User:        *owner,
		DiscordPath: *discordPath,
		Mode:        routing.ModeNetns,
		Version:     update.Version,
		CheckUpdate: true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "service:", errtext.Translate(err))
		return 1
	}
	if restart != nil {
		fmt.Fprintln(os.Stderr, "service: relaunching into", restart.Version)
		code, err := restart.Relaunch()
		if err != nil {
			fmt.Fprintln(os.Stderr, "service:", errtext.Translate(err))
		}
		return code
	}
	return 0
}

// migrateInstall moves an install made under an old name to the current one
// (sysinstall.Installer.Migrate), at a start that no update relaunched: then
// the service is idle, not serving the connection the update came with.
func migrateInstall() {
	if !update.Enabled() || update.Relaunched() {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	err = Installer().Migrate(exe, func(from sysinstall.Layout) error {
		out, err := exec.Command("systemd-run", "--unit=shade-handoff", "--collect", "--quiet",
			sysinstall.Current().Bin, "system", "handoff", "-from", from.Name).CombinedOutput()
		if err != nil {
			return fmt.Errorf("systemd-run: %v: %s", err, out)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "service: moving the install to", sysinstall.Current().Prefix, "failed:", err)
	}
}
