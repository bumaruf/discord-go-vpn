// Package servicemode is the service's entry point, shared by every executable
// that runs as the service: the arguments systemd or the Windows Service
// Control Manager start it with, the Windows service's registration, and the
// Linux install, which the service migrates at its start.
package servicemode

// Command is the first argument that runs an executable as the service.
const Command = "service"

// Args returns the service's own arguments when args, os.Args[1:], ask for the
// service mode.
func Args(args []string) ([]string, bool) {
	if len(args) == 0 || args[0] != Command {
		return nil, false
	}
	return args[1:], true
}
