package startup

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/connectiontoken"
	"github.com/bumaruf/discord-go-vpn/internal/profile"
	"github.com/bumaruf/discord-go-vpn/internal/profile/profiletest"
)

type reporter struct{ asked int }

func (*reporter) Step(Step, State, string, float64) {}
func (*reporter) Tell(string)                       {}
func (r *reporter) Ask() (string, error) {
	r.asked++
	return "", errors.New("no token typed in a test")
}

// accountServer refuses every session with reason.
func accountServer(t *testing.T, reason string) profile.Provisioning {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, reason, http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	return profile.Provisioning{Server: srv.URL, Session: "gvs_test"}
}

// isolateConfig points os.UserConfigDir at an empty folder, so no saved token leaks in.
func isolateConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux
	t.Setenv("AppData", dir)         // Windows
	t.Setenv("HOME", dir)            // macOS
}

func saveToken(t *testing.T) *profiletest.Provisiond {
	p := profiletest.NewProvisiond(t)
	connectiontoken.Save(connectiontoken.Token{Server: p.URL, Fingerprint: p.Fingerprint(), Invite: "vpn_test"})
	return p
}

func TestAnExpiredSessionFallsBackToTheSavedToken(t *testing.T) {
	isolateConfig(t)
	p := saveToken(t)

	res, err := access(Options{Account: accountServer(t, "sessão expirada; entre de novo")}, &reporter{})
	if err != nil {
		t.Fatalf("access: %v, want the saved token to lease", err)
	}
	if res.Source != nil {
		defer res.Source.Close()
	}
	if res.Provision.Token != "vpn_test" || len(p.Calls("/lease")) != 1 {
		t.Errorf("provision = %+v with %d leases, want the saved token's", res.Provision, len(p.Calls("/lease")))
	}
}

func TestARefusedSessionWithoutATokenSaysWhy(t *testing.T) {
	isolateConfig(t)
	r := &reporter{}

	_, err := access(Options{Account: accountServer(t, "esta conta está suspensa")}, r)
	if !errors.Is(err, profile.ErrSignedOut) || err.Error() != "esta conta está suspensa" {
		t.Errorf("err = %v, want ErrSignedOut with the server's reason", err)
	}
	if r.asked != 0 {
		t.Error("asked for a connection token: an account signs in again")
	}
}

func TestARefusedSessionAndARefusedTokenNeverAskForAnother(t *testing.T) {
	isolateConfig(t)
	p := saveToken(t)
	p.LeaseStatus = http.StatusUnauthorized
	r := &reporter{}

	_, err := access(Options{Account: accountServer(t, "esta conta está suspensa")}, r)
	if !errors.Is(err, profile.ErrSignedOut) || err.Error() != "esta conta está suspensa" {
		t.Errorf("err = %v, want the session's reason", err)
	}
	if r.asked != 0 {
		t.Error("asked for a connection token: an account signs in again")
	}
	if connectiontoken.Saved() != "" {
		t.Error("the refused token is still saved")
	}
}
