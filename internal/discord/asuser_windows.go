//go:build windows

package discord

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// RestartAsUser reopens Discord without this process's elevation, which an
// elevated Discord would inherit, losing file drag-and-drop. Explorer opens it,
// since Explorer runs as the session user. Under the Windows service, which
// runs as SYSTEM in a session of its own, Discord opens in the console session
// as the person logged in there.
func RestartAsUser(explicit string) (string, error) {
	if !runningAsSystem() {
		exe, err := Resolve(explicit)
		if err != nil {
			return "", err
		}
		Stop()
		// explorer.exe returns at once and reports nothing about what it opens.
		if err := exec.Command("explorer.exe", exe).Start(); err != nil {
			return "", fmt.Errorf("pedindo ao Explorer para abrir %s: %w", exe, err)
		}
		return exe, nil
	}

	token, err := consoleUserToken()
	if err != nil {
		return "", err
	}
	defer token.Close()
	// Resolve looks in LOCALAPPDATA, which SYSTEM has a folder of its own for.
	if profile, err := token.GetUserProfileDirectory(); err == nil {
		_ = os.Setenv("LOCALAPPDATA", filepath.Join(profile, "AppData", "Local"))
	}
	exe, err := Resolve(explicit)
	if err != nil {
		return "", err
	}
	Stop()
	if err := startAs(token, exe); err != nil {
		return "", fmt.Errorf("abrindo %s na sessão de quem está no computador: %w", exe, err)
	}
	return exe, nil
}

func runningAsSystem() bool {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	return err == nil && user.User.Sid.Equals(system)
}

func consoleUserToken() (windows.Token, error) {
	session := windows.WTSGetActiveConsoleSessionId()
	if session == 0xFFFFFFFF {
		return 0, fmt.Errorf("ninguém está logado no computador")
	}
	var token windows.Token
	if err := windows.WTSQueryUserToken(session, &token); err != nil {
		return 0, fmt.Errorf("lendo quem está logado: %w", err)
	}
	return token, nil
}

func startAs(token windows.Token, exe string) error {
	env, err := token.Environ(false)
	if err != nil {
		return err
	}
	block := utf16.Encode([]rune(strings.Join(env, "\x00") + "\x00\x00"))
	cmdline, err := windows.UTF16PtrFromString(windows.EscapeArg(exe))
	if err != nil {
		return err
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(exe))
	if err != nil {
		return err
	}
	desktop, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return err
	}
	si := &windows.StartupInfo{Desktop: desktop}
	si.Cb = uint32(unsafe.Sizeof(*si))
	var pi windows.ProcessInformation
	const flags = windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_NEW_PROCESS_GROUP
	if err := windows.CreateProcessAsUser(token, nil, cmdline, nil, nil, false, flags, &block[0], dir, si, &pi); err != nil {
		return err
	}
	_ = windows.CloseHandle(pi.Thread)
	_ = windows.CloseHandle(pi.Process)
	return nil
}
