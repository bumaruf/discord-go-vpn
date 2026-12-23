package desktop

import (
	"errors"

	"golang.org/x/sys/windows"

	"github.com/bumaruf/discord-go-vpn/internal/serviceinstall"
)

func platformRegistration() registration { return scmRegistration{} }

type scmRegistration struct{}

func (scmRegistration) Stopped() bool { return serviceinstall.Stopped() }

func (scmRegistration) Restart() error {
	err := serviceinstall.StartElevated()
	switch {
	case errors.Is(err, windows.ERROR_CANCELLED):
		// The person said no at the UAC prompt: the button stays.
		return nil
	case errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST):
		return errors.New("não achei o programa do serviço do Shade; reinstale o app")
	case err != nil:
		return errors.New("o Windows não deixou reiniciar o serviço")
	}
	return nil
}
