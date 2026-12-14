package control

// SocketPath is where the Linux service listens; systemd creates its directory.
const SocketPath = "/run/shade/control.sock"

// PipeName is where the Windows service listens.
const PipeName = `\\.\pipe\shade`

// The names before each rename (docs/legacy.md), newest first: a service from
// before it listens only there, and the current one listens there too for
// clients from before it.
var (
	legacySocketPaths = []string{"/run/govpn/control.sock", "/run/discord-go-vpn/control.sock"}
	legacyPipeNames   = []string{`\\.\pipe\govpn`}
)

// SocketPaths lists where a Linux service may listen, the current name first.
func SocketPaths() []string { return append([]string{SocketPath}, legacySocketPaths...) }

// PipeNames lists where a Windows service may listen, the current name first.
func PipeNames() []string { return append([]string{PipeName}, legacyPipeNames...) }
