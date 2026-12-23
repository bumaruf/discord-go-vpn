//go:build windows

package servicemode

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/errorreport"
	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
	"github.com/bumaruf/discord-go-vpn/internal/product"
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/service"
	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

const (
	serviceName       = servicemove.Name
	legacyServiceName = servicemove.LegacyName
)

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
	case RemoveV1:
		removeV1(args[1:])
		return 0
	case Foreground:
		console.AttachParentConsole()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		return serve(ctx, update.New(), reporting(ctx))
	}
	// Services installed by earlier versions would stay stopped after updating, or take longer.
	if m, err := mgr.Connect(); err == nil {
		for _, name := range servicemove.Names {
			if s, err := m.OpenService(name); err == nil {
				restartAfterUpdates(s)
				_ = s.Close()
			}
		}
		_ = m.Disconnect()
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

func serve(ctx context.Context, updates *update.Updater, reports *errorreport.Reporter) int {
	restart, err := service.Run(ctx, service.Options{
		Mode: routing.ModeWiresock, Version: update.Version, Updates: newerReleases(updates), Reports: reports,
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
		reports := reporting(ctx)
		updates := update.New()
		if updates.Rescue(ctx) != nil {
			update.Settled()
			done <- restartCode
			return
		}
		// Before serving, which opens the current pipe the new service needs. The install this
		// may wait for stops this service, so requests are answered meanwhile.
		if moveService(ctx) || ctx.Err() != nil {
			update.Settled()
			done <- 0
			return
		}
		done <- serve(ctx, updates, reports)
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

// startService is the desktop app's "Reiniciar serviço": a release before the Shade rename
// leaves its service stopped after updating until the next boot (docs/legacy.md).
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
// answers, which under the old name comes after its move to the new one.
func StartStoppedService() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func() { _ = m.Disconnect() }()
	c := scm{m}
	name := ""
	for _, n := range servicemove.Names {
		if c.Exists(n) {
			name = n
			break
		}
	}
	if name == "" {
		return errServiceMissing
	}
	if err := c.with(name, func(s *mgr.Service) error {
		if st, err := s.Query(); err != nil || st.State != svc.Stopped {
			return err
		}
		// An install or a move may have just started it.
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
	mover, plan, done, err := servicePlan(exe)
	if err != nil {
		return failWith(err)
	}
	defer done()
	// Reporting waits for the person, so it comes after the lock.
	if err := withServiceLock(func(waited bool) error {
		if err := mover.Install(plan, waited); err != nil {
			return err
		}
		return registerShell(plan.To.Exe)
	}); err != nil {
		return failWith(err)
	}
	if !quiet {
		console.Report(fmt.Sprintf("Shade instalado em %s.", filepath.Dir(plan.To.Exe)), false)
	}
	return 0
}

// lockService waits until no other process installs, moves or removes the service.
func lockService(ctx context.Context) (release func(), waited bool, err error) {
	path, err := programFiles(servicemove.LockFile)
	if err != nil {
		return nil, false, err
	}
	return servicemove.Acquire(ctx, func() (func(), error) { return servicemove.TryLock(path) })
}

func withServiceLock(do func(waited bool) error) error {
	release, waited, err := lockService(context.Background())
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

// moveService runs Moving; true means this service was deleted and stops now.
func moveService(ctx context.Context) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	mover, plan, done, err := servicePlan(exe)
	if err != nil {
		return false
	}
	defer done()
	stops, err := Moving{
		Exe: exe, Installed: plan.To.Exe,
		Lock: func() (func(), error) {
			release, _, err := lockService(ctx)
			return release, err
		},
		Move:            func() (bool, error) { return mover.Move(plan) },
		RemoveOldFolder: func() { mover.RemoveLeftovers(plan) },
		Register:        registerShell,
		RemoveV1:        func(paths []string) { startRemoval(plan.To.Exe, paths) },
	}.Run()
	if err != nil {
		log.Printf("service: moving to the %s service: %v", serviceName, err)
	}
	return stops
}

func servicePlan(exe string) (*servicemove.Mover, servicemove.Plan, func(), error) {
	installed, err := installedExe()
	if err != nil {
		return nil, servicemove.Plan{}, nil, err
	}
	legacyDir, err := programFiles("Go VPN") // old folder, docs/legacy.md
	if err != nil {
		return nil, servicemove.Plan{}, nil, err
	}
	m, err := mgr.Connect()
	if err != nil {
		return nil, servicemove.Plan{}, nil, err
	}
	mover := &servicemove.Mover{
		SCM: scm{m}, Answers: func() (string, bool) { return serviceAnswers(m) }, Wait: 20 * time.Second, Version: update.Version,
	}
	plan := servicemove.Plan{
		From:    legacyServiceName,
		FromDir: legacyDir,
		To: servicemove.Service{
			Name:        serviceName,
			Exe:         installed,
			DisplayName: "Shade",
			Description: product.Tagline + " Este serviço segura a rede das salas e o túnel do Discord.",
		},
		Source: exe,
		Marker: filepath.Join(filepath.Dir(exe), migrationMarker),
	}
	return mover, plan, func() { _ = m.Disconnect() }, nil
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
		for _, name := range servicemove.Names {
			if !c.Exists(name) {
				continue
			}
			_ = c.Stop(name)
			if err := c.Delete(name); err != nil {
				return err
			}
		}
		// After the service, whose recovery actions would start it again.
		closeWindows(exe)
		removeShell()
		removeFolder(filepath.Dir(exe))
		if lock, err := programFiles(servicemove.LockFile); err == nil {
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

// startRemoval has the install remove paths, which this process holds, once it's gone.
func startRemoval(installed string, paths []string) {
	cmd := exec.Command(installed, append([]string{Command, removeV1Arg}, paths...)...)
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

// removeV1 waits for the processes of a v1 install to end, closing those its v1 app and the
// v1 console waiting with the replaced exe run, which the window replaces; what stays held
// goes at the next boot, when this runs as administrator.
func removeV1(paths []string) {
	for _, path := range paths {
		if appFile(path) || strings.HasSuffix(path, ".old") {
			closeWindows(path)
		}
	}
	for _, path := range removeWhenFree(paths, 30*time.Second) {
		deleteAtBoot(path)
	}
}

// scm is servicemove.SCM over the Service Control Manager.
type scm struct{ m *mgr.Mgr }

func (c scm) Exists(name string) bool {
	s, err := c.m.OpenService(name)
	if err != nil {
		return false
	}
	_ = s.Close()
	return true
}

func (c scm) Create(sv servicemove.Service) error {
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
