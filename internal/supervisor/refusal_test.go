package supervisor

import (
	"errors"
	"net/http"
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/profile"
)

func TestRunSaysTheAccountMustSignInAgain(t *testing.T) {
	for name, status := range map[string]int{"401": http.StatusUnauthorized, "403": http.StatusForbidden} {
		t.Run(name, func(t *testing.T) {
			opts := Options{Provision: profile.Provisioning{Server: "https://vpn.example.com", Session: "gvs_test"}}
			h := newHarness(t, opts, step{profileErr: &profile.StatusError{StatusCode: status}})
			h.run()

			if got := h.waits[0].status.LastError; !errors.Is(got, profile.ErrSignedOut) {
				t.Errorf("LastError = %v, want ErrSignedOut", got)
			}
		})
	}
}
