//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"time"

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
	}
	return serviceExit(restart != nil, err)
}

type handler struct{}

func (handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	// v1.1.3 registered the service without the restart after an update; serving is what
	// checks for one.
	if err := repairRecovery(); err != nil {
		fmt.Fprintln(os.Stderr, "service: the restart after updates may stay off:", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- serve(ctx) }()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}

	for {
		select {
		case code := <-done:
			cancel()
			if code == exitUpdated {
				// Ending without reporting the stop is a crash to the SCM, which it restarts
				// even while the exit codes don't count: Windows documents that setting as
				// taking effect at the next boot.
				os.Exit(code)
			}
			return code != exitStopped, uint32(code)
		case req := <-requests:
			switch req.Cmd {
			case svc.Interrogate:
				status <- req.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				<-done
				return false, exitStopped
			}
		}
	}
}

func repairRecovery() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func() { _ = m.Disconnect() }()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return err
	}
	defer s.Close()
	return restartOnFailure(scmRecovery{s})
}

type scmRecovery struct{ s *mgr.Service }

func (r scmRecovery) restartAfter(delays []time.Duration, reset time.Duration) error {
	actions := make([]mgr.RecoveryAction, len(delays))
	for i, d := range delays {
		actions[i] = mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: d}
	}
	return r.s.SetRecoveryActions(actions, uint32(reset.Seconds()))
}

func (r scmRecovery) countExitCodes() error { return r.s.SetRecoveryActionsOnNonCrashFailures(true) }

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

	if s, err := m.OpenService(serviceName); err == nil {
		// Already there: point it at this binary.
		_ = s.Close()
		if code := uninstallService(); code != 0 {
			return code
		}
	}
	s, err := m.CreateService(serviceName, exe, mgr.Config{
		DisplayName: "Go VPN",
		Description: "Segura o túnel do Discord e a rede das salas do Go VPN.",
		StartType:   mgr.StartAutomatic,
	}, "service")
	if err != nil {
		return failWith(err)
	}
	defer s.Close()
	if err := restartOnFailure(scmRecovery{s}); err != nil {
		fmt.Fprintln(os.Stderr, "O serviço pode ficar parado depois de uma atualização:", errtext.Translate(err))
	}
	if err := s.Start(); err != nil {
		return failWith(err)
	}
	fmt.Println("Serviço do Go VPN instalado e iniciado.")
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
