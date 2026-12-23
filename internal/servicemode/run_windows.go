//go:build windows

package servicemode

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
	"github.com/bumaruf/discord-go-vpn/internal/product"
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/service"
	"github.com/bumaruf/discord-go-vpn/internal/serviceinstall"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

const serviceName = serviceinstall.Name

// Run is what the Service Control Manager runs ("shade service"); from a
// console it serves in the foreground, for debugging. "install" and
// "uninstall" register it.
func Run(args []string) int {
	switch ServiceMode(args, underSCM) {
	// In a console build, elevated, these run in a console of their own, which would close
	// before the result could be read.
	case Install:
		return holdWindow(installService(args[1:]))
	case Uninstall:
		return holdWindow(uninstallService(args[1:]))
	case Start:
		return startService()
	case Foreground:
		console.AttachParentConsole()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		return serve(ctx, update.New())
	}
	if err := svc.Run(serviceName, handler{}); err != nil {
		return 1
	}
	return 0
}

func underSCM() bool {
	isService, err := svc.IsWindowsService()
	return err == nil && isService
}

// restartCode is the exit code of a service leaving for the release it installed
// (restartAfterUpdates).
const restartCode = 3

func serve(ctx context.Context, updates *update.Updater) int {
	restart, err := service.Run(ctx, service.Options{
		Mode: routing.ModeWiresock, Version: update.Version, Updates: newerReleases(updates),
	})
	if err != nil {
		log.Printf("service: %v", err)
		return 1
	}
	update.Settled()
	if restart != nil {
		return restartCode
	}
	return 0
}

type handler struct{}

func (handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() {
		updates := update.New()
		if updates.Rescue(ctx) != nil {
			update.Settled()
			done <- restartCode
			return
		}
		done <- serve(ctx, updates)
	}()

	for {
		select {
		case code := <-done:
			cancel()
			// A nonzero exit code makes the recovery action restart the service.
			return code != 0, uint32(code)
		case req := <-requests:
			switch req.Cmd {
			case svc.Interrogate:
				status <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				<-done
				return false, 0
			}
		}
	}
}

func holdWindow(code int) int {
	console.HoldWindow()
	return code
}

// startService is the desktop app's "Reiniciar serviço".
func startService() int {
	console.EnsureElevated()
	if conn, err := control.Dial(); err == nil {
		// Already up, as after a second click.
		_ = conn.Close()
		return 0
	}
	if err := StartStoppedService(); err != nil {
		return failWith(err)
	}
	return 0
}

// StartStoppedService starts the registered service when it is stopped and waits until it
// answers.
func StartStoppedService() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func() { _ = m.Disconnect() }()
	c := scm{m}
	if !c.Exists(serviceName) {
		return errServiceMissing
	}
	if err := c.with(serviceName, func(s *mgr.Service) error {
		if st, err := s.Query(); err != nil || st.State != svc.Stopped {
			return err
		}
		// An install may have just started it.
		return ignoring(s.Start(), windows.ERROR_SERVICE_ALREADY_RUNNING)
	}); err != nil {
		return err
	}
	fmt.Println("ligando o serviço do Shade…")
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		if conn, err := control.Dial(); err == nil {
			_ = conn.Close()
			return nil
		}
	}
	return errors.New("o serviço do Shade não respondeu")
}

var errServiceMissing = errors.New("o serviço do Shade não está instalado")

func installService(args []string) int {
	quiet, err := quietFlag(args)
	if err != nil {
		return failWith(err)
	}
	console.EnsureElevated()
	exe, err := os.Executable()
	if err != nil {
		return failWith(err)
	}
	installed, err := installedExe()
	if err != nil {
		return failWith(err)
	}
	m, err := mgr.Connect()
	if err != nil {
		return failWith(err)
	}
	defer func() { _ = m.Disconnect() }()
	installer := serviceinstall.Installer{
		SCM: scm{m}, Source: exe,
		Service: serviceinstall.Service{
			Name:        serviceName,
			Exe:         installed,
			DisplayName: "Shade",
			Description: product.Tagline + " Este serviço segura a rede das salas e o túnel do Discord.",
		},
		Answers: func() (string, bool) { return serviceAnswers(m) }, Wait: 20 * time.Second, Version: update.Version,
	}
	// Reporting waits for the person, so it comes after the lock.
	if err := withServiceLock(func(waited bool) error {
		// A v1 service would hold the pipe the new one needs to answer on.
		if v1 := (scm{m}); v1.Exists("govpn") {
			_ = v1.Stop("govpn")
			_ = v1.Delete("govpn")
		}
		if err := installer.Install(waited); err != nil {
			return err
		}
		return registerShell(installed)
	}); err != nil {
		return failWith(err)
	}
	if !quiet {
		console.Report(fmt.Sprintf("Shade instalado em %s.", filepath.Dir(installed)), false)
	}
	return 0
}

// withServiceLock runs do once no other process installs or removes the service.
func withServiceLock(do func(waited bool) error) error {
	path, err := programFiles(serviceinstall.LockFile)
	if err != nil {
		return err
	}
	release, waited, err := serviceinstall.Acquire(context.Background(), func() (func(), error) { return serviceinstall.TryLock(path) })
	if err != nil {
		return err
	}
	defer release()
	return do(waited)
}

func quietFlag(args []string) (bool, error) {
	flags := flag.NewFlagSet(Command, flag.ContinueOnError)
	quiet := flags.Bool("quiet", false, "report only a failure, for the installer")
	err := flags.Parse(args)
	return *quiet, err
}

// serviceAnswers reports whether the shade service itself answers on its
// pipe, and its release: any user may create a pipe under a free name, so the pipe's server
// must be the service's process.
func serviceAnswers(m *mgr.Mgr) (string, bool) {
	conn, err := control.DialPipe(control.PipeName)
	if err != nil {
		return "", false
	}
	defer conn.Close()
	pipe, ok := conn.Raw().(interface{ Fd() uintptr })
	if !ok {
		return "", false
	}
	var pid uint32
	if windows.GetNamedPipeServerProcessId(windows.Handle(pipe.Fd()), &pid) != nil || pid != servicePID(m) {
		return "", false
	}
	_ = conn.Raw().SetReadDeadline(time.Now().Add(2 * time.Second))
	var ev control.Event
	if conn.Receive(&ev) != nil || ev.Hello == nil {
		return "", false
	}
	return ev.Hello.Version, true
}

func servicePID(m *mgr.Mgr) uint32 {
	s, err := m.OpenService(serviceName)
	if err != nil {
		return 0
	}
	defer s.Close()
	st, err := s.Query()
	if err != nil {
		return 0
	}
	return st.ProcessId
}

// uninstallService removes the program, its service and registerShell's entries, keeping
// each person's config folder, so a reinstall finds their session.
func uninstallService(args []string) int {
	quiet, err := quietFlag(args)
	if err != nil {
		return failWith(err)
	}
	console.EnsureElevated()
	exe, err := installedExe()
	if err != nil {
		return failWith(err)
	}
	m, err := mgr.Connect()
	if err != nil {
		return failWith(err)
	}
	defer func() { _ = m.Disconnect() }()
	if err := withServiceLock(func(bool) error {
		c := scm{m}
		if c.Exists(serviceName) {
			_ = c.Stop(serviceName)
			if err := c.Delete(serviceName); err != nil {
				return err
			}
		}
		// After the service, whose recovery actions would start it again.
		closeWindows(exe)
		removeShell()
		removeFolder(filepath.Dir(exe))
		if lock, err := programFiles(serviceinstall.LockFile); err == nil {
			deleteAtBoot(lock)
		}
		return nil
	}); err != nil {
		return failWith(err)
	}
	if !quiet {
		console.Report("Shade removido. A sua sessão e as suas configurações ficam guardadas para quando instalar de novo.", false)
	}
	return 0
}

// scm is serviceinstall.SCM over the Service Control Manager.
type scm struct{ m *mgr.Mgr }

func (c scm) Exists(name string) bool {
	s, err := c.m.OpenService(name)
	if err != nil {
		return false
	}
	_ = s.Close()
	return true
}

func (c scm) Create(sv serviceinstall.Service) error {
	s, err := c.m.CreateService(sv.Name, sv.Exe, mgr.Config{
		DisplayName: sv.DisplayName, Description: sv.Description, StartType: mgr.StartAutomatic,
	}, Command)
	if err != nil {
		return err
	}
	defer s.Close()
	restartAfterUpdates(s)
	return nil
}

func (c scm) with(name string, do func(*mgr.Service) error) error {
	s, err := c.m.OpenService(name)
	if err != nil {
		return err
	}
	defer s.Close()
	return do(s)
}

func (c scm) Start(name string) error {
	return ignoring(c.with(name, func(s *mgr.Service) error { return s.Start() }), windows.ERROR_SERVICE_ALREADY_RUNNING)
}

func (c scm) Delete(name string) error {
	return ignoring(c.with(name, func(s *mgr.Service) error { return s.Delete() }),
		windows.ERROR_SERVICE_MARKED_FOR_DELETE, windows.ERROR_SERVICE_DOES_NOT_EXIST)
}

// ignoring is err, or nil when it is one of codes.
func ignoring(err error, codes ...error) error {
	for _, code := range codes {
		if errors.Is(err, code) {
			return nil
		}
	}
	return err
}

func (c scm) Stop(name string) error {
	return ignoring(c.with(name, func(s *mgr.Service) error {
		sent := false
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(300 * time.Millisecond) {
			st, err := s.Query()
			if err != nil || st.State == svc.Stopped {
				return err
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("o serviço %s não parou", name)
			}
			if !sent {
				_, err := s.Control(svc.Stop)
				sent = err == nil
				// Refused while it starts, as when it comes back from an update, or already stops.
				if err := ignoring(err, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL, windows.ERROR_SERVICE_NOT_ACTIVE); err != nil {
					return err
				}
			}
		}
	}), windows.ERROR_SERVICE_DOES_NOT_EXIST)
}

const failuresReset = 10 * time.Minute

// restartAfterUpdates lets the recovery actions start the new binary: an update exits with a
// nonzero code, which the SCM counts as a failure only with this flag. The count starts over
// after failuresReset without one, so an update is always the first and comes back in 2 s, while a
// service that keeps crashing waits longer each time.
func restartAfterUpdates(s *mgr.Service) {
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 2 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 10 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, uint32(failuresReset.Seconds())); err != nil {
		log.Printf("service: the restarts stay as they were: %v", err)
	}
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		log.Printf("service: the restart after updates stays off: %v", err)
	}
}

func failWith(err error) int {
	console.Report(errtext.Translate(err), true)
	return 1
}
