//go:build e2e && windows

package winservice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/control"
	"github.com/bumaruf/discord-go-vpn/internal/profile/profiletest"
	"github.com/bumaruf/discord-go-vpn/internal/startup"
)

// TestTheServiceTakesTheTokenOfShadeToken is shade -token with the service installed: the
// service leases with the token and saves it in SYSTEM's profile, and a second shade -token
// switches the running tunnel to its own.
func TestTheServiceTakesTheTokenOfShadeToken(t *testing.T) {
	m, err := mgr.Connect()
	if err != nil {
		t.Fatalf("the SCM (the job runs as administrator): %v", err)
	}
	t.Cleanup(func() { _ = m.Disconnect() })
	programFiles, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		t.Fatal(err)
	}
	systemRoot, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(programFiles, "Shade")
	saved := filepath.Join(systemRoot, `config\systemprofile\AppData\Roaming\shade\token`)
	cleanup := func() {
		for _, name := range []string{"shade", "govpn"} {
			stopAndDelete(m, name)
		}
		_ = os.RemoveAll(dir)
		_ = os.Remove(saved)
	}
	cleanup()
	t.Cleanup(cleanup)

	exe := filepath.Join(dir, "shade.exe")
	build(t, exe)
	install(t, m, "shade", exe)
	waitFor(t, "shade serving", func() bool { return state(m, "shade") == svc.Running && answers(t, control.PipeName, pid(m, "shade")) })

	prov := profiletest.NewProvisiond(t)
	token := connectiontoken.Token{Server: prov.URL, Fingerprint: prov.Fingerprint(), Invite: "vpn_64wu72y2-4vjhv8yv-hmanr9te"}
	conn, err := control.Dial()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// A stalled service fails the test, with its cleanup, before go test's own timeout.
	_ = conn.Raw().SetDeadline(time.Now().Add(timeout))
	asks := &askCounter{}
	_, sess, err := control.AttachWithToken(conn, asks, token.String())
	if err != nil {
		t.Fatalf("AttachWithToken: %v", err)
	}
	if !sess.Leasing || asks.asked != 0 {
		t.Errorf("session %+v after %d asks; want leasing with the token, unasked", sess, asks.asked)
	}
	if len(prov.Calls("/lease")) == 0 {
		t.Error("the service never leased with the token")
	}
	if data, err := os.ReadFile(saved); err != nil || strings.TrimSpace(string(data)) != token.String() {
		t.Errorf("SYSTEM's saved token = %q, %v; want the one shade -token brought", data, err)
	}

	other := token
	other.Invite = "vpn_9x2kq7mz-3hd8wq1c-p5tr6ne4"
	again, err := control.Dial()
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	_ = again.Raw().SetDeadline(time.Now().Add(timeout))
	if _, _, err := control.AttachWithToken(again, asks, other.String()); err != nil {
		t.Fatalf("AttachWithToken on the running tunnel: %v", err)
	}
	waitFor(t, "the running tunnel to switch tokens", func() bool {
		data, _ := os.ReadFile(saved)
		return strings.TrimSpace(string(data)) == other.String()
	})
}

type askCounter struct{ asked int }

func (a *askCounter) Step(startup.Step, startup.State, string, float64) {}
func (a *askCounter) Tell(string)                                       {}
func (a *askCounter) Ask() (string, error)                              { a.asked++; return "", os.ErrClosed }
