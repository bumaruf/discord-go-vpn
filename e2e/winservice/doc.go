// Package winservice runs the Windows install, its uninstall, its updates and the migration of a v1 install
// (its govpn service moved to shade, its govpn.exe opened by hand) against the real Service
// Control Manager, on a throwaway Windows machine as administrator (the CI's windows-latest):
// go test -tags e2e ./e2e/winservice/.
package winservice
