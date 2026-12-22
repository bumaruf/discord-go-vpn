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
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/bumaruf/discord-go-vpn/internal/desktop"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
	"github.com/bumaruf/discord-go-vpn/internal/product"
	"github.com/bumaruf/discord-go-vpn/internal/servicemode"
	"github.com/bumaruf/discord-go-vpn/internal/window"
)

//go:embed all:frontend/dist
var assets embed.FS

const trayIconSize = 32

const singleInstanceID = "dev.bumaruf.govpn"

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
	awaitPrevious()
	shadeFile, fromMemory := window.Launched()
	if fromMemory {
		window.NameProcess()
	}

	em := &emitter{}
	sh := &shell{}
	core := desktop.New(em, reopener{sh})

	app := application.New(application.Options{
		Name:        "Shade",
		Description: product.Description,
		Services: []application.Service{
			application.NewService(&service{core}),
			application.NewService(sh),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		// "govpn" stays in two internal names: the window class the menu entries name
		// (sysinstall's appWMClass), and singleInstanceID, which an app still open from
		// before the rename holds.
		Linux: application.LinuxOptions{
			ProgramName:                   "govpn",
			DisableQuitOnLastWindowClosed: true,
		},
		Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: singleInstanceID,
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
		Name:      "main",
		Title:     "Shade",
		Width:     window.Width,
		Height:    window.Height,
		MinWidth:  window.Width,
		MinHeight: window.Height,
		// The window has one size; tiling compositors float it for that.
		DisableResize:       true,
		MaximiseButtonState: application.ButtonHidden,
		BackgroundColour:    application.NewRGB(0, 0, 0),
		URL:                 "/",
		Hidden:              hasArg(os.Args[1:], window.HiddenFlag),
		EnableFileDrop:      true,
		Frameless:           frameless,
		// The page refuses the menu too (browser.ts), which is all there is on Linux.
		DefaultContextMenuDisabled: true,
	})
	sh.window = window
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		em.Emit(desktop.EventFilesDropped, e.Context().DroppedFiles())
	})
	// Once the window exists; each time it comes back from the tray, show does it.
	var placed sync.Once
	window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		placed.Do(func() {
			roundCorners(window)
			sh.place()
		})
	})
	// Closing the window leaves the app in the tray, like the tunnel it shows.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		window.Hide()
		e.Cancel()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(desktop.EclipsePNG(idleColor, trayIconSize))
	tray.SetTooltip("Shade")
	tray.SetMenu(trayMenu(app, core, sh))
	tray.OnClick(sh.show)
	go followTray(app, tray)

	if !core.AutostartSet() && sh.SetAutostart(true) == nil {
		_ = core.MarkAutostartSet()
	}
	openLinks(core, os.Args[1:])

	if err := app.Run(); err != nil {
		console.Report(errtext.Translate(err), true)
		os.Exit(1)
	}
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
			tray.SetIcon(desktop.EclipsePNG(c, trayIconSize))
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
