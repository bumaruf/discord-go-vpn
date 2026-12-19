package servicemode

// Mode is what the Windows executable does with the service's arguments.
type Mode int

const (
	// UnderSCM serves as the shade service.
	UnderSCM Mode = iota
	// Foreground serves from a console, for debugging.
	Foreground
	// Install registers the service from this executable.
	Install
	// Uninstall removes the service.
	Uninstall
	// Start starts a stopped service: the app's "Reiniciar serviço".
	Start
	// RemoveLeftovers removes what a v1 install left (leftovers), run from the install.
	RemoveLeftovers
)

const removeLeftoversArg = "remove-leftovers"

// ServiceMode picks the mode for the arguments Args returned; underSCM reports
// whether the Service Control Manager started this process.
func ServiceMode(args []string, underSCM func() bool) Mode {
	if len(args) > 0 {
		switch args[0] {
		case "install":
			return Install
		case "uninstall":
			return Uninstall
		case "start":
			return Start
		case removeLeftoversArg:
			return RemoveLeftovers
		}
	}
	if underSCM() {
		return UnderSCM
	}
	return Foreground
}
