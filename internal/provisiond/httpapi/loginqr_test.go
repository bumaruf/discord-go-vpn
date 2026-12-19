package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/contracttest"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
)

func TestLoginQRRoutes(t *testing.T) {
	as := newAccountServer(t)
	as.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})
	pc := as.sessionFor(t, "bia@exemplo.com")

	if rec := as.post(t, "/v2/auth/login-qr", struct{}{}); rec.Code != http.StatusUnauthorized {
		t.Errorf("creating a login QR without a session = %d, want 401", rec.Code)
	}
	rec := as.serve(as.authed(t, http.MethodPost, "/v2/auth/login-qr", pc, struct{}{}))
	assertStatus(t, rec, http.StatusOK)
	qr := decode[loginQRResponse](t, rec.Body.Bytes())
	if want := as.clock.now().Add(2 * time.Minute).UTC().Format(time.RFC3339); qr.Code == "" || qr.ExpiresAt != want {
		t.Fatalf("login QR = %+v, want a code expiring at %s", qr, want)
	}

	redeem := loginQRRedeemRequest{Code: qr.Code, DeviceName: " Pixel 8\n"}
	rec = as.post(t, "/v2/auth/login-qr/redeem", redeem)
	assertStatus(t, rec, http.StatusOK)
	phone := decode[pollResponse](t, rec.Body.Bytes())
	if phone.Status != pollApproved || phone.SessionToken == "" || phone.SessionToken == pc || phone.Account == nil || phone.Account.Nickname != "bia" {
		t.Fatalf("redeem = %+v, want a new session of bia's account", phone)
	}
	if id, ok, _ := as.accounts.Authenticate(t.Context(), phone.SessionToken); !ok || id.DeviceName != "Pixel 8" {
		t.Errorf("the phone's session = %+v, %v; want the cleaned device name", id, ok)
	}

	used := as.post(t, "/v2/auth/login-qr/redeem", redeem)
	unknown := as.post(t, "/v2/auth/login-qr/redeem", loginQRRedeemRequest{Code: "made-up"})
	if used.Code != http.StatusGone || used.Code != unknown.Code || used.Body.String() != unknown.Body.String() {
		t.Errorf("used QR = %d %q, unknown QR = %d %q; want the same 410", used.Code, used.Body.String(), unknown.Code, unknown.Body.String())
	}

	rec = as.serve(as.authed(t, http.MethodPost, "/v2/auth/login-qr", pc, struct{}{}))
	expired := decode[loginQRResponse](t, rec.Body.Bytes())
	as.clock.advance(account.LoginQRTTL)
	if rec := as.post(t, "/v2/auth/login-qr/redeem", loginQRRedeemRequest{Code: expired.Code}); rec.Code != http.StatusGone || rec.Body.String() != unknown.Body.String() {
		t.Errorf("expired QR = %d %q, want the same 410", rec.Code, rec.Body.String())
	}
}

func TestSuspendedAccountRedeemsNoLoginQR(t *testing.T) {
	as := newAccountServer(t)
	a := as.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	pc := as.sessionFor(t, "bia@exemplo.com")
	qr := decode[loginQRResponse](t, as.serve(as.authed(t, http.MethodPost, "/v2/auth/login-qr", pc, struct{}{})).Body.Bytes())

	as.store.Accounts[a.ID].Status = account.StatusSuspended
	if rec := as.post(t, "/v2/auth/login-qr/redeem", loginQRRedeemRequest{Code: qr.Code}); rec.Code != http.StatusForbidden {
		t.Errorf("redeem for a suspended account = %d %q, want 403", rec.Code, rec.Body.String())
	}
}

func TestLoginQRContractFixtures(t *testing.T) {
	t.Run("login QR", func(t *testing.T) { contracttest.AssertRoundTrip[loginQRResponse](t, "auth-login-qr-response.json") })
	t.Run("redeem request", func(t *testing.T) {
		contracttest.AssertRoundTrip[loginQRRedeemRequest](t, "auth-login-qr-redeem-request.json")
	})
}
