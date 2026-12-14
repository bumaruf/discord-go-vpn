//go:build windows

package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/bumaruf/discord-go-vpn/internal/errtext"
	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
	"github.com/bumaruf/discord-go-vpn/internal/routing"
	"github.com/bumaruf/discord-go-vpn/internal/service"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

const serviceName = "govpn"

// runService is what the Service Control Manager runs ("govpn service"); from
// a console it serves in the foreground, for debugging. "install" and
// "uninstall" register it.
func runService(args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "install":
			return installService()
		case "uninstall":
			return uninstallService()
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
		if s, err := m.OpenService(serviceName); err == nil {
			restartAfterUpdates(s)
			_ = s.Close()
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
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- serve(ctx) }()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}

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

func installService() int {
	console.EnsureElevated()
	exe, err := os.Executable()
	if err != nil {
		return failWith(err)
	}
	m, err := mgr.Connect()
	if err != nil {
		return failWith(err)
	}
	defer func() { _ = m.Disconnect() }()

	programFiles, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return failWith(err)
	}
	// Copied before the old service goes, so a failed copy leaves it in place.
	installed, err := installBinary(exe, programFiles)
	if err != nil {
		return failWith(err)
	}
	if s, err := m.OpenService(serviceName); err == nil {
		_ = s.Close()
		if code := uninstallService(); code != 0 {
			return code
		}
	}
	s, err := m.CreateService(serviceName, installed, mgr.Config{
		DisplayName: "Go VPN",
		Description: "Segura o túnel do Discord e a rede das salas do Go VPN.",
		StartType:   mgr.StartAutomatic,
	}, "service")
	if err != nil {
		return failWith(err)
	}
	defer s.Close()
	_ = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 2 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 10 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, uint32((24 * time.Hour).Seconds()))
	restartAfterUpdates(s)
	if err := s.Start(); err != nil {
		return failWith(err)
	}
	fmt.Printf("Serviço do Go VPN instalado em %s e iniciado.\n", installed)
	return 0
}

func uninstallService() int {
	console.EnsureElevated()
	m, err := mgr.Connect()
	if err != nil {
		return failWith(err)
	}
	defer func() { _ = m.Disconnect() }()
	s, err := m.OpenService(serviceName)
	if err != nil {
		fmt.Println("O serviço do Go VPN não está instalado.")
		return 0
	}
	defer s.Close()
	if st, err := s.Control(svc.Stop); err == nil {
		for deadline := time.Now().Add(20 * time.Second); st.State != svc.Stopped && time.Now().Before(deadline); {
			time.Sleep(300 * time.Millisecond)
			if st, err = s.Query(); err != nil {
				break
			}
		}
	}
	if err := s.Delete(); err != nil {
		return failWith(err)
	}
	fmt.Println("Serviço do Go VPN removido.")
	return 0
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
