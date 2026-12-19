// Command shade runs Discord inside a WireGuard tunnel without modifying the
// client, and connects the person's rooms.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/bumaruf/discord-go-vpn/internal/app"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/servicemode"
)

func main() {
	// The Linux install's two halves, the root service and the session's tray,
	// and the account and room commands.
	if args, ok := servicemode.Args(os.Args[1:]); ok {
		os.Exit(servicemode.Run(args))
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "tray":
			os.Exit(runTray())
		case "icon":
			os.Exit(writeIcon(os.Args[2:]))
		case "system":
			os.Exit(runSystem(os.Args[2:]))
		case "login":
			os.Exit(runLogin(os.Args[2:]))
		case "logout":
			os.Exit(runLogout(os.Args[2:]))
		case "rooms":
			os.Exit(runRooms(os.Args[2:]))
		case "send":
			os.Exit(runSend(os.Args[2:]))
		case "receive":
			os.Exit(runReceive(os.Args[2:]))
		}
	}
	if code, ok := openWindow(os.Args[1:]); ok {
		os.Exit(code)
	}

	configPath := flag.String("c", "", "perfil .conf do WireGuard (o padrão é procurar na pasta do programa)")
	discordPath := flag.String("discord", "", "caminho do executável do Discord (quando a busca automática não acha)")
	tokenFlag := flag.String("token", "", "atalho: o token de conexão dgv1_... (o padrão é pedir no terminal)")
	noUpdate := flag.Bool("no-update", false, "não procurar uma versão nova ao abrir")
	flag.Usage = func() { printUsage(flag.CommandLine) }
	flag.Parse()
	if *configPath == "" {
		// A .conf dropped on shade.exe, or opened with it, arrives as a plain argument.
		*configPath = droppedProfile(flag.CommandLine)
	}
	if cmd := unknownCommand(flag.CommandLine); cmd != "" && cmd != *configPath {
		fmt.Fprintf(os.Stderr, "comando desconhecido: %s\n\n", cmd)
		flag.Usage()
		exitWith(2)
	}

	mode := routing.Default()
	if mode == "" {
		fmt.Fprintf(os.Stderr, "não há modo disponível em %s: o túnel por processo existe só no Linux (netns) e no Windows (wiresock)\n", runtime.GOOS)
		exitWith(1)
	}

	if *configPath != "" {
		if _, err := os.Stat(*configPath); err != nil {
			fmt.Fprintf(os.Stderr, "não consegui ler %s\n", *configPath)
			exitWith(1)
		}
	}
	// Picked before asking the service: a .conf beside the program raises its own tunnel.
	profilePath := pickProfile(*configPath)

	// With the service installed, it holds the tunnel; otherwise WireSock needs
	// this process elevated.
	if mode == routing.ModeWiresock && !serviceHolds(profilePath) {
		console.EnsureElevated()
		if profilePath == "" {
			// A service an update left stopped holds the tunnel once started; without one,
			// this process raises its own.
			_ = servicemode.StartStoppedService()
		}
	}

	exitWith(app.Run(app.Options{
		ConfigPath:  profilePath,
		DiscordPath: *discordPath,
		Mode:        mode,
		TokenFlag:   *tokenFlag,
		CheckUpdate: !*noUpdate,
	}))
}

// unknownCommand returns the first argument left after the flags: the subcommands are matched
// before them, so it is one this program doesn't have.
func unknownCommand(fs *flag.FlagSet) string {
	return fs.Arg(0)
}

func droppedProfile(fs *flag.FlagSet) string {
	if fs.NArg() == 1 && strings.EqualFold(filepath.Ext(fs.Arg(0)), ".conf") {
		return fs.Arg(0)
	}
	return ""
}

// serviceHolds says whether the run attaches to the service (internal/app)
// rather than raising a tunnel of its own.
func serviceHolds(configPath string) bool {
	if configPath != "" {
		return false
	}
	conn, err := control.Dial()
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// printUsage is the flag package's default usage with the header in Portuguese.
func printUsage(fs *flag.FlagSet) {
	fmt.Fprintf(fs.Output(), "Uso de %s:\n", fs.Name())
	fs.PrintDefaults()
	fmt.Fprint(fs.Output(), "\nComandos da conta e das salas:\n  login    entra na sua conta (ou cria, com -invite)\n  logout   sai da conta\n  rooms    lista, cria e entra em salas; rooms up liga a rede delas\n  send     manda arquivos direto para outro PC, com um código de 4 dígitos\n  receive  recebe os arquivos pelo código\n")
}

func exitWith(code int) {
	console.HoldWindow()
	os.Exit(code)
}

// pickProfile returns "" when there is no file; access then comes from the connection token.
func pickProfile(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if profiles := profile.Discover(); len(profiles) > 0 {
		return profiles[0]
	}
	return ""
}
