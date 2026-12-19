// Package winservice runs the Windows install, its uninstall and the move of the service from
// govpn to shade against the real Service Control Manager, on a throwaway Windows machine as
// administrator (the CI's windows-latest): go test -tags e2e ./e2e/winservice/.
package winservice
