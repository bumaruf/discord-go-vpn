package desktop

import (
	"errors"

	"golang.org/x/sys/windows"

	"github.com/bumaruf/discord-go-vpn/internal/platform/console"
	"github.com/bumaruf/discord-go-vpn/internal/servicemove"
)

func platformRegistration() registration { return scmRegistration{} }

type scmRegistration struct{}

func (scmRegistration) Stopped() bool { return servicemove.Stopped() }

// Restart runs the service's own binary as administrator to start it: a person can't.
func (scmRegistration) Restart() error {
	exe, err := servicemove.Executable()
	if err != nil {
		return errors.New("não achei o programa do serviço do Shade; reinstale o app")
	}
	err = console.RunElevated(exe, "service start", windows.SW_HIDE)
	if errors.Is(err, windows.ERROR_CANCELLED) {
		// The person said no at the UAC prompt: the button stays.
		return nil
	}
	if err != nil {
		return errors.New("o Windows não deixou reiniciar o serviço")
	}
	return nil
}
