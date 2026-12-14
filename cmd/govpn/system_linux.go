//go:build linux && !android

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/sysinstall"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

const systemUsage = `Uso: shade system install -user NOME [-binary CAMINHO] [-app CAMINHO]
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
	in := installer()
	var err error
	switch args[0] {
	case "install":
		err = systemInstall(in, args[1:])
	case "uninstall":
		fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
		purge := fs.Bool("purge", false, "apaga também o token e a sessão salvos")
		_ = fs.Parse(args[1:])
		stopSessionClients()
		err = in.Uninstall(*purge)
		if err == nil && *purge {
			say("removido, inclusive o token salvo.")
		} else if err == nil {
			say("removido. O token salvo ficou em " + sysinstall.Current().State + "; -purge apaga.")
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
	owner := fs.String("user", "", "de quem é o Discord que o túnel leva")
	binary := fs.String("binary", "", "o programa a instalar (o padrão é este)")
	app := fs.String("app", "", "o app de desktop a instalar ao lado; sem ele, a bandeja")
	_ = fs.Parse(args)
	u, err := user.Lookup(*owner)
	if *owner == "" || *owner == "root" || err != nil {
		return fmt.Errorf("não sei de quem é o Discord: passe -user com o seu usuário")
	}
	if *binary == "" {
		if *binary, err = os.Executable(); err != nil {
			return err
		}
	}
	if err := in.Install(sysinstall.Options{Owner: *owner, Binary: *binary, App: *app, Homes: []string{"/root", u.HomeDir}}); err != nil {
		return err
	}
	cur := sysinstall.Current()
	say("serviço ativo (systemctl status " + cur.UnitName() + ")")
	session := []string{cur.Link, "tray"}
	if *app != "" {
		session = []string{cur.App, "--hidden"}
	}
	// The app and the tray belong to the desktop session; its systemd user
	// manager has the session's environment when the compositor exported it.
	run := append([]string{"--user", "--machine=" + *owner + "@", "--collect", "--quiet"}, session...)
	if _, err := os.Stat(filepath.Join("/run/user", u.Uid, "bus")); err == nil && exec.Command("systemd-run", run...).Run() == nil {
		say("aberto na bandeja")
	} else {
		say("abre no próximo login")
	}
	if *app != "" {
		say("pronto. Abra o Shade pelo menu de aplicativos e entre com o seu e-mail.")
	} else {
		say("pronto. A bandeja conecta o túnel; o painel abre por ela, ou com: shade")
	}
	return nil
}

// systemHandoff runs outside both units, started by the old install's service
// (migrateInstall), since it stops that service.
func systemHandoff(in *sysinstall.Installer, args []string) error {
	fs := flag.NewFlagSet("handoff", flag.ExitOnError)
	from := fs.String("from", "", "")
	_ = fs.Parse(args)
	for _, old := range sysinstall.Legacies() {
		if old.Name == *from {
			return in.Handoff(old)
		}
	}
	return fmt.Errorf("unknown install %q", *from)
}

// migrateInstall moves an install made under an old name to the current one,
// once per release: it writes the new install beside the old and starts the
// handoff, which stops this service. Failing leaves this service as it was.
func migrateInstall() {
	if !update.Enabled() {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	in := installer()
	from, ok := in.Pending(exe)
	if !ok {
		return
	}
	if err := in.Prepare(from, exe); err != nil {
		fmt.Fprintln(os.Stderr, "service: moving the install to", sysinstall.Current().Prefix, "failed:", err)
		return
	}
	cmd := exec.Command("systemd-run", "--unit=shade-handoff", "--collect", "--quiet",
		sysinstall.Current().Bin, "system", "handoff", "-from", from.Name)
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "service: starting the handoff failed: %v: %s\n", err, out)
	}
}

// stopSessionClients closes the tray and the app of every install, which run
// in the desktop session, outside the service's unit.
func stopSessionClients() {
	for _, l := range append([]sysinstall.Layout{sysinstall.Current()}, sysinstall.Legacies()...) {
		for _, pattern := range []string{l.Bin + " tray", l.Link + " tray", "^" + l.App} {
			_ = exec.Command("pkill", "-f", pattern).Run()
		}
	}
}

func installer() *sysinstall.Installer {
	return &sysinstall.Installer{
		Root: "/", Systemd: systemctl{}, Answers: serviceAnswers,
		Wait: 20 * time.Second, Version: update.Version, Icon: menuIcon(),
	}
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
		return errors.New("systemctl " + fmt.Sprint(args) + ": " + string(out))
	}
	return nil
}

func (s systemctl) Reload() error             { return s.run("daemon-reload") }
func (s systemctl) Enable(unit string) error  { return s.run("enable", unit) }
func (s systemctl) Disable(unit string) error { return s.run("disable", unit) }
func (s systemctl) Start(unit string) error   { return s.run("start", unit) }
func (s systemctl) Restart(unit string) error { return s.run("restart", unit) }
func (s systemctl) Stop(unit string) error    { return s.run("stop", unit) }

func say(s string) { fmt.Println("  " + s) }
