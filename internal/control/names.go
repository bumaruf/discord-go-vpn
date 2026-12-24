package control

// SocketPath is where the Linux service listens; systemd creates its directory.
const SocketPath = "/run/shade/control.sock"

// PipeName is where the Windows service listens.
const PipeName = `\\.\pipe\shade`
