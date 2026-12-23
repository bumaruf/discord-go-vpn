//go:build linux && !android

package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"

	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/servicemode"
	"github.com/bumaruf/discord-go-vpn/internal/sysinstall"
	"github.com/bumaruf/discord-go-vpn/internal/window"
	"github.com/bumaruf/discord-go-vpn/internal/window/embedded"
)

const systemUsage = `Uso: shade system install [-user NOME] [-binary CAMINHO]
       shade system uninstall [-purge]`

// runSystem is the Linux install, which install.sh hands over to.
func runSystem(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, systemUsage)
		return 2
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "rode como root (sudo)")
		return 1
	}
	in := servicemode.Installer()
	var err error
	switch args[0] {
	case "install":
		err = systemInstall(in, args[1:])
	case "uninstall":
		fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
		purge := fs.Bool("purge", false, "apaga também os dados do serviço")
		_ = fs.Parse(args[1:])
		window.StopAll()
		err = in.Uninstall(*purge)
		if err == nil && *purge {
			say("removido, inclusive os dados do serviço.")
		} else if err == nil {
			say("removido. A sua conta e as configurações do app ficaram; os dados do serviço, em " + sysinstall.Current().State + " (-purge apaga).")
		}
	default:
		fmt.Fprintln(os.Stderr, systemUsage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", errtext.Translate(err))
		return 1
	}
	return 0
}

func systemInstall(in *sysinstall.Installer, args []string) error {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	owner := fs.String("user", "", "de quem é o Discord que o túnel leva (o padrão é quem pediu a instalação)")
	binary := fs.String("binary", "", "o programa a instalar (o padrão é este)")
	_ = fs.Parse(args)
	if *owner == "" {
		*owner = in.Owner(ownerHints())
	}
	u, err := user.Lookup(*owner)
	if *owner == "" || *owner == "root" || err != nil {
		return fmt.Errorf("não sei de quem é o Discord: rode sudo %s system install -user SEU_USUARIO", sysinstall.Current().Bin)
	}
	if *binary == "" {
		if *binary, err = os.Executable(); err != nil {
			return err
		}
	}
	if err := in.Install(sysinstall.Options{Owner: *owner, Binary: *binary}); err != nil {
		return err
	}
	cur := sysinstall.Current()
	say("serviço ativo (systemctl status " + cur.UnitName + ")")
	// What runs in the session is the previous version's, from memory.
	window.StopAll()
	exe := embedded.Window()
	if hint, lacking := window.InstallHintFor(exe); lacking {
		say(hint)
		say("o serviço já funciona; com o pacote instalado, abra o Shade pelo menu de aplicativos.")
		return nil
	}
	// The window belongs to the desktop session, whose systemd user manager has
	// the session's environment when the compositor exported it. Opened once,
	// it turns its own start at login on.
	run := []string{"--user", "--machine=" + *owner + "@", "--collect", "--quiet", cur.Bin, window.HiddenFlag}
	if _, err := os.Stat(filepath.Join("/run/user", u.Uid, "bus")); err == nil && exe != nil && exec.Command("systemd-run", run...).Run() == nil {
		say("aberto na bandeja; daqui em diante abre sozinho a cada login")
		say("pronto. Entre com o seu e-mail pelo ícone do Shade na bandeja.")
	} else {
		say("pronto. Abra o Shade pelo menu de aplicativos e entre com o seu e-mail; depois disso ele abre sozinho a cada login.")
	}
	return nil
}

// ownerHints is for an install without -user: a package's.
func ownerHints() sysinstall.OwnerHints {
	h := sysinstall.OwnerHints{SudoUser: os.Getenv("SUDO_USER")}
	if uid := os.Getenv("PKEXEC_UID"); uid != "" {
		if u, err := user.LookupId(uid); err == nil {
			h.PkexecUser = u.Username
		}
	}
	if out, err := exec.Command("loginctl", "list-users", "--no-legend").Output(); err == nil {
		h.LoggedIn = sysinstall.DesktopUsers(string(out))
	}
	return h
}

func say(s string) { fmt.Println("  " + s) }
