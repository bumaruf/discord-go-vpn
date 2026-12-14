// Package winservice runs the move of the Windows service from govpn to shade against the real
// Service Control Manager, on a throwaway Windows machine as administrator (the CI's
// windows-latest): go test -tags e2e ./e2e/winservice/.
package winservice
