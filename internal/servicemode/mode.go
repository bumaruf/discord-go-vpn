package servicemode

// Mode is what the Windows executable does when it starts.
type Mode int

const (
	// Window opens the desktop app.
	Window Mode = iota
	// UnderSCM serves as the shade service.
	UnderSCM
	// Foreground serves from a console, for debugging.
	Foreground
	Install
	Uninstall
	// Start starts a stopped service: the app's "Reiniciar serviço".
	Start
)

// WindowsMode picks the mode for args, os.Args[1:]. underSCM reports whether
// the Service Control Manager started this process.
func WindowsMode(args []string, underSCM func() bool) Mode {
	serviceArgs, ok := Args(args)
	if !ok {
		return Window
	}
	return serviceMode(serviceArgs, underSCM)
}

func serviceMode(args []string, underSCM func() bool) Mode {
	if len(args) > 0 {
		switch args[0] {
		case "install":
			return Install
		case "uninstall":
			return Uninstall
		case "start":
			return Start
		}
	}
	if underSCM() {
		return UnderSCM
	}
	return Foreground
}
