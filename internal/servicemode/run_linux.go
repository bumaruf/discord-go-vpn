//go:build linux && !android

package servicemode

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/service"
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

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	updates := update.New()
	if installed := updates.Rescue(ctx); installed != nil {
		return relaunch(installed)
	}
	reports := reporting(ctx)

	restart, err := service.Run(ctx, service.Options{
		User:        *owner,
		DiscordPath: *discordPath,
		Mode:        routing.ModeNetns,
		Version:     update.Version,
		Updates:     newerReleases(updates),
		Reports:     reports,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "service:", errtext.Translate(err))
		return 1
	}
	if restart != nil {
		return relaunch(restart)
	}
	update.Settled()
	return 0
}

func relaunch(installed *update.Installed) int {
	update.Settled()
	fmt.Fprintln(os.Stderr, "service: relaunching into", installed.Version)
	fmt.Fprintln(os.Stderr, "service:", errtext.Translate(installed.Relaunch()))
	return 1
}
