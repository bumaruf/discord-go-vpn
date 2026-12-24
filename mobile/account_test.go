//go:build linux

package mobile

import (
	"testing"

	"github.com/bumaruf/discord-go-vpn/internal/apiclient"
	"github.com/bumaruf/discord-go-vpn/internal/signin/signintest"
)

func TestSigningUpWithAKeyAndTheCode(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const email, key = "bia@exemplo.com", "SHADE-RE5T-SMNJ-H8QB"
	srv := signintest.New(t)
	srv.Keys = []string{key}

	if l, err := StartLogin(srv.URL, email, "", "Pixel 8"); err != nil || !l.KeyRequired {
		t.Fatalf("StartLogin of a new email = %+v, %v; want the key asked for", l, err)
	}
	l, err := StartLogin(srv.URL, email, key, "Pixel 8")
	if err != nil || l.KeyRequired {
		t.Fatalf("StartLogin with the key = %+v, %v", l, err)
	}
	if refusal := l.EnterCode("000000"); refusal == nil || refusal.Over || refusal.Reason == "" {
		t.Fatalf("a wrong code = %+v, want another try", refusal)
	}
	if refusal := l.EnterCode(signintest.Code); refusal != nil {
		t.Fatalf("the right code = %+v", refusal)
	}
	if sess, ok := apiclient.LoadSession(); !ok || sess.Token != "gvs_ok" || sess.Server != srv.URL {
		t.Errorf("saved session = %+v, %v", sess, ok)
	}
}
