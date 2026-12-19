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

// install.sh tells a release that installs itself by this text: keep
// "shade system install" in it.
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
		purge := fs.Bool("purge", false, "apaga também o token salvo pelo serviço")
		_ = fs.Parse(args[1:])
		stopSessionClients()
		err = in.Uninstall(*purge)
		if err == nil && *purge {
			say("removido, inclusive o token salvo.")
		} else if err == nil {
			say("removido. A sua conta e as configurações do app ficaram; o token salvo ficou em " + sysinstall.Current().State + " (-purge apaga).")
		}
	case "handoff":
		err = systemHandoff(in, args[1:])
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
		*owner, _ = in.Owner(ownerHints())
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
	if err := in.Install(sysinstall.Options{Owner: *owner, Binary: *binary, Homes: []string{"/root", u.HomeDir}}); err != nil {
		return err
	}
	cur := sysinstall.Current()
	say("serviço ativo (systemctl status " + cur.UnitName() + ")")
	// What runs in the session is the previous version's, from memory or an old install.
	stopSessionClients()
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

// ownerHints is who asked for an install without -user: a package's
// (build/package/postinstall.sh).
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

// systemHandoff runs outside both units, started by the old install's service
// (servicemode.Run), since it stops that service.
func systemHandoff(in *sysinstall.Installer, args []string) error {
	fs := flag.NewFlagSet("handoff", flag.ExitOnError)
	from := fs.String("from", "", "the old install's name, as in sysinstall.Legacies")
	_ = fs.Parse(args)
	for _, old := range sysinstall.Legacies() {
		if old.Name == *from {
			return in.Handoff(old)
		}
	}
	return fmt.Errorf("instalação desconhecida: %q", *from)
}

// stopSessionClients closes the window, and the tray and the app of the
// installs from before v2, which run in the desktop session, outside the
// service's unit.
func stopSessionClients() {
	window.StopAll()
	for _, l := range sysinstall.All() {
		for _, pattern := range []string{l.Bin + " tray", l.Link + " tray", "^" + l.App} {
			_ = exec.Command("pkill", "-f", pattern).Run()
		}
	}
}

func say(s string) { fmt.Println("  " + s) }
