//go:build app

// Command shade-app is the desktop window and tray over internal/desktop, and
// on Windows the whole client: built as shade.exe, a window program that the SCM
// also runs as the service. It needs CGO and WebKitGTK on Linux, so it builds
// only with -tags app, apart from the static shade binary; the frontend in
// frontend/ is built first (make app).
package main

import (
	"context"
	"embed"
	"image/color"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/bumaruf/discord-go-vpn/internal/desktop"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
	"github.com/bumaruf/discord-go-vpn/internal/servicemode"
	"github.com/bumaruf/discord-go-vpn/internal/ui"
	"github.com/bumaruf/discord-go-vpn/internal/update"
	"github.com/bumaruf/discord-go-vpn/internal/window"
)

//go:embed all:frontend/dist
var assets embed.FS

const (
	trayIconSize  = 32
	updateTimeout = 2 * time.Minute
)

var (
	idleColor    = color.NRGBA{0x8F, 0x8F, 0x8F, 0xFF}
	healthyColor = color.NRGBA{0x45, 0xD4, 0x83, 0xFF}
	busyColor    = color.NRGBA{0xF5, 0xA6, 0x23, 0xFF}
)

// emitter forwards desktop events to the window; the app exists only once
// Run starts, after the service was built.
type emitter struct{ app *application.App }

func (e *emitter) Emit(name string, data any) {
	if e.app != nil {
		e.app.Event.Emit(name, data)
	}
}

// service is desktop.App bound to the frontend, started with the window.
type service struct{ *desktop.App }

func (s *service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.Start(ctx)
	return nil
}

func (s *service) ServiceShutdown() error {
	s.Stop()
	return nil
}

func main() {
	if args, ok := servicemode.Args(os.Args[1:]); ok {
		os.Exit(servicemode.Run(args))
	}
	if here, code := servicemode.OpenFromInstall(os.Args[1:]); !here {
		os.Exit(code)
	}
	// Run from memory by shade (internal/window), the window is that file, which the service updates.
	shadeFile, fromMemory := window.Launched()
	if fromMemory {
		window.NameProcess()
	} else {
		selfUpdate()
	}

	em := &emitter{}
	core := desktop.New(em)
	sh := &shell{}

	app := application.New(application.Options{
		Name:        "Shade",
		Description: "Discord no túnel e salas para jogar em rede",
		Services: []application.Service{
			application.NewService(&service{core}),
			application.NewService(sh),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		// "govpn" stays in two internal names: the window class the menu entries name
		// (sysinstall's appWMClass), and the single-instance id, which an app still open from
		// before the rename holds.
		Linux: application.LinuxOptions{
			ProgramName:                   "govpn",
			DisableQuitOnLastWindowClosed: true,
		},
		Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "dev.bumaruf.govpn",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				sh.show()
				openLinks(core, data.Args)
			},
		},
	})
	em.app = app
	sh.app = app
	sh.autostart = wailsAutostart{app.Autostart}
	if fromMemory {
		if dir, err := window.AutostartDir(); err == nil {
			sh.autostart = window.Autostart{Dir: dir, Executable: shadeFile}
		}
	}

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "Shade",
		Width:            800,
		Height:           560,
		MinWidth:         800,
		MinHeight:        560,
		BackgroundColour: application.NewRGB(0, 0, 0),
		URL:              "/",
		Hidden:           hasArg(os.Args[1:], window.HiddenFlag),
		EnableFileDrop:   true,
	})
	sh.window = window
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		em.Emit(desktop.EventFilesDropped, e.Context().DroppedFiles())
	})
	// Closing the window leaves the app in the tray, like the tunnel it shows.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		window.Hide()
		e.Cancel()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(ui.EclipsePNG(idleColor, trayIconSize))
	tray.SetTooltip("Shade")
	tray.SetMenu(trayMenu(app, core, sh))
	tray.OnClick(sh.show)
	go followTray(app, tray)

	if prefs := core.Settings(); !prefs.AutostartSet {
		if sh.SetAutostart(true) == nil {
			prefs.AutostartSet = true
			_ = core.SaveSettings(prefs)
		}
	}
	openLinks(core, os.Args[1:])

	if err := app.Run(); err != nil {
		console.Report(errtext.Translate(err), true)
		os.Exit(1)
	}
}

// selfUpdate replaces the app with a newer signed release before anything
// opens, as the CLI does; any failure only means running this version.
func selfUpdate() {
	ctx, cancel := context.WithTimeout(context.Background(), updateTimeout)
	defer cancel()
	installed, err := update.InstallApp(ctx, nil)
	if err != nil || installed == nil {
		return
	}
	code, err := installed.Relaunch()
	if err != nil {
		console.Report(errtext.Translate(err), true)
	}
	os.Exit(code)
}

func trayMenu(app *application.App, core *desktop.App, sh *shell) *application.Menu {
	menu := application.NewMenu()
	menu.Add("Abrir o Shade").OnClick(func(*application.Context) { sh.show() })
	menu.AddSeparator()
	menu.Add("Ligar o túnel do Discord").OnClick(func(*application.Context) { _ = core.DiscordConnect() })
	menu.Add("Desligar o túnel do Discord").OnClick(func(*application.Context) { _ = core.DiscordDisconnect() })
	menu.AddSeparator()
	menu.Add("Fechar o Shade").OnClick(func(*application.Context) { app.Quit() })
	return menu
}

// followTray colors the icon by the Discord tunnel's state.
func followTray(app *application.App, tray *application.SystemTray) {
	last := ""
	app.Event.On(desktop.EventState, func(ev *application.CustomEvent) {
		st, ok := ev.Data.(desktop.State)
		if !ok {
			return
		}
		c := idleColor
		switch {
		case st.Discord.Healthy:
			c = healthyColor
		case st.Discord.Phase != "idle":
			c = busyColor
		}
		label := "Shade · Discord " + st.Discord.Label
		if label != last {
			last = label
			tray.SetTooltip(label)
			tray.SetIcon(ui.EclipsePNG(c, trayIconSize))
		}
	})
}

func openLinks(core *desktop.App, args []string) {
	for _, arg := range args {
		if desktop.IsAppLink(arg) {
			core.OpenLink(arg)
		}
	}
}

func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}
