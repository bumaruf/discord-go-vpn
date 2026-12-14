//go:build windows

package main

import (
	"context"
	"errors"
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
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/service"
	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

const (
	serviceName       = servicemove.Name
	legacyServiceName = servicemove.LegacyName
)

// runService is what the Service Control Manager runs ("shade service"); from
// a console it serves in the foreground, for debugging. "install" and
// "uninstall" register it.
func runService(args []string) int {
	if len(args) > 0 {
		switch args[0] {
		// Elevated, these run in a console of their own, which would close before the result
		// could be read.
		case "install":
			return holdWindow(installService())
		case "uninstall":
			return holdWindow(uninstallService())
		case "start":
			return startService()
		}
	}
	isService, err := svc.IsWindowsService()
	if err != nil || !isService {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		return serve(ctx)
	}
	// Services installed by earlier versions lack the flag, and would stay stopped after updating.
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

func serve(ctx context.Context) int {
	restart, err := service.Run(ctx, service.Options{
		Mode: routing.ModeWiresock, Version: update.Version, CheckUpdate: true,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "service:", errtext.Translate(err))
		return 1
	}
	if restart != nil {
		// The new binary is in place; the recovery action installService sets
		// starts it.
		return 3
	}
	return 0
}

type handler struct{}

func (handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	// Before serving, which opens the current pipe the new service needs.
	if moveService() {
		return false, 0
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- serve(ctx) }()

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
	if err := startStoppedService(); err != nil {
		return failWith(err)
	}
	fmt.Println("Serviço do Shade rodando.")
	return 0
}

// startStoppedService starts the registered service when it is stopped and waits until it
// answers, which under the old name comes after its move to the new one.
func startStoppedService() error {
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
		return s.Start()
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

func installService() int {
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
	if err := mover.Install(plan); err != nil {
		return failWith(err)
	}
	fmt.Printf("Serviço do Shade instalado em %s e iniciado.\n", plan.To.Exe)
	return 0
}

// moveService swaps the service under the old name, which this process runs
// as when it isn't the current install's binary, for the current one; true
// means this service was deleted and stops now.
func moveService() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	mover, plan, done, err := servicePlan(exe)
	if err != nil {
		return false
	}
	defer done()
	if same, _ := servicemove.SamePath(exe, plan.To.Exe); same {
		mover.RemoveLeftovers(plan)
		return false
	}
	moved, err := mover.Move(plan)
	if err != nil {
		log.Printf("service: moving to the %s service failed: %v", serviceName, err)
	}
	return moved
}

func servicePlan(exe string) (*servicemove.Mover, servicemove.Plan, func(), error) {
	m, err := mgr.Connect()
	if err != nil {
		return nil, servicemove.Plan{}, nil, err
	}
	programFiles, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		_ = m.Disconnect()
		return nil, servicemove.Plan{}, nil, err
	}
	mover := &servicemove.Mover{
		SCM: scm{m}, Answers: func() bool { return serviceAnswers(m) }, Wait: 20 * time.Second, Version: update.Version,
	}
	plan := servicemove.Plan{
		From:    legacyServiceName,
		FromDir: filepath.Join(programFiles, "Go VPN"), // old folder, docs/legacy.md
		To: servicemove.Service{
			Name:        serviceName,
			Exe:         filepath.Join(programFiles, "Shade", "shade.exe"),
			DisplayName: "Shade",
			Description: "Segura o túnel do Discord e a rede das salas do Shade.",
		},
		Source: exe,
		Marker: filepath.Join(filepath.Dir(exe), "shade-migration-failed"),
	}
	return mover, plan, func() { _ = m.Disconnect() }, nil
}

// serviceAnswers reports whether the shade service itself answers on its
// pipe: any user may create a pipe under a free name, so the pipe's server
// must be the service's process.
func serviceAnswers(m *mgr.Mgr) bool {
	conn, err := control.DialPipe(control.PipeName)
	if err != nil {
		return false
	}
	defer conn.Close()
	pipe, ok := conn.Raw().(interface{ Fd() uintptr })
	if !ok {
		return false
	}
	var pid uint32
	if windows.GetNamedPipeServerProcessId(windows.Handle(pipe.Fd()), &pid) != nil || pid != servicePID(m) {
		return false
	}
	_ = conn.Raw().SetReadDeadline(time.Now().Add(2 * time.Second))
	var ev control.Event
	return conn.Receive(&ev) == nil && ev.Hello != nil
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

func uninstallService() int {
	console.EnsureElevated()
	m, err := mgr.Connect()
	if err != nil {
		return failWith(err)
	}
	defer func() { _ = m.Disconnect() }()
	c := scm{m}
	found := false
	for _, name := range servicemove.Names {
		if !c.Exists(name) {
			continue
		}
		found = true
		_ = c.Stop(name)
		if err := c.Delete(name); err != nil {
			return failWith(err)
		}
	}
	if !found {
		fmt.Println("O serviço do Shade não está instalado.")
		return 0
	}
	fmt.Println("Serviço do Shade removido.")
	return 0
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
	}, "service")
	if err != nil {
		return err
	}
	defer s.Close()
	_ = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 2 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 10 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, uint32((24 * time.Hour).Seconds()))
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
	return c.with(name, func(s *mgr.Service) error { return s.Start() })
}

func (c scm) Delete(name string) error {
	return c.with(name, func(s *mgr.Service) error { return s.Delete() })
}

func (c scm) Stop(name string) error {
	return c.with(name, func(s *mgr.Service) error {
		st, err := s.Control(svc.Stop)
		if err != nil {
			if q, qerr := s.Query(); qerr == nil && q.State == svc.Stopped {
				return nil
			}
			return err
		}
		for deadline := time.Now().Add(20 * time.Second); st.State != svc.Stopped; {
			if time.Now().After(deadline) {
				return fmt.Errorf("o serviço %s não parou", name)
			}
			time.Sleep(300 * time.Millisecond)
			if st, err = s.Query(); err != nil {
				return err
			}
		}
		return nil
	})
}

// restartAfterUpdates lets the recovery actions start the new binary: an update exits with a
// nonzero code, which the SCM counts as a failure only with this flag.
func restartAfterUpdates(s *mgr.Service) {
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		log.Printf("service: the restart after updates stays off: %v", err)
	}
}

func failWith(err error) int {
	fmt.Fprintln(os.Stderr, errtext.Translate(err))
	return 1
}

func writeIcon([]string) int {
	fmt.Fprintln(os.Stderr, "icon: only on Linux")
	return 2
}

func runTray() int {
	fmt.Fprintln(os.Stderr, "a bandeja separada só existe no Linux; no Windows ela abre junto com o programa")
	return 2
}
