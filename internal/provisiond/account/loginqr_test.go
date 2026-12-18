package account_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
)

func TestLoginQRGivesTheSameAccountANewSession(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.store.AddAccount(account.Account{Email: "bia@exemplo.com", Nickname: "bia"})

	qr, err := f.svc.CreateLoginQR(ctx, a.ID)
	if err != nil {
		t.Fatalf("CreateLoginQR: %v", err)
	}
	// 32 random bytes in unpadded base64url.
	if len(qr.Code) < 43 {
		t.Errorf("code %q is too short to be unguessable", qr.Code)
	}
	if want := f.now.Add(2 * time.Minute); !qr.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", qr.ExpiresAt, want)
	}
	for hash := range f.store.LoginQRs {
		if strings.Contains(hash, qr.Code) {
			t.Errorf("the store keeps the code itself: %q", hash)
		}
	}

	res, err := f.svc.RedeemLoginQR(ctx, qr.Code, "Pixel 8")
	if err != nil || !strings.HasPrefix(res.Token, account.SessionPrefix) || res.Account.ID != a.ID || res.Account.Nickname != "bia" {
		t.Fatalf("RedeemLoginQR = %+v, %v; want a session of bia's account", res, err)
	}
	id, ok, err := f.svc.Authenticate(ctx, res.Token)
	if err != nil || !ok || id.Account.ID != a.ID || id.DeviceName != "Pixel 8" {
		t.Fatalf("Authenticate the phone's session = %+v, %v, %v", id, ok, err)
	}

	if _, err := f.svc.RedeemLoginQR(ctx, qr.Code, "Pixel 8"); !errors.Is(err, account.ErrLoginQRGone) {
		t.Errorf("redeeming the same QR again = %v, want ErrLoginQRGone", err)
	}
}

func TestLoginQRRefusesExpiredAndUnknownCodesAlike(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})

	qr, err := f.svc.CreateLoginQR(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(account.LoginQRTTL)

	for name, code := range map[string]string{"expired": qr.Code, "unknown": "made-up", "empty": ""} {
		if res, err := f.svc.RedeemLoginQR(ctx, code, "Pixel 8"); !errors.Is(err, account.ErrLoginQRGone) || res.Token != "" {
			t.Errorf("%s code: RedeemLoginQR = %+v, %v; want ErrLoginQRGone", name, res, err)
		}
	}
}

func TestSuspendedAccountCannotRedeemALoginQR(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})

	qr, err := f.svc.CreateLoginQR(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.store.Accounts[a.ID].Status = account.StatusSuspended

	if res, err := f.svc.RedeemLoginQR(ctx, qr.Code, "Pixel 8"); !errors.Is(err, account.ErrSuspended) || res.Token != "" {
		t.Errorf("RedeemLoginQR of a suspended account = %+v, %v; want ErrSuspended", res, err)
	}
}

func TestSuspendingTheAccountSignsOutTheQRSession(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	qr, err := f.svc.CreateLoginQR(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	phone, err := f.svc.RedeemLoginQR(ctx, qr.Code, "Pixel 8")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.svc.Authenticate(ctx, phone.Token); !ok {
		t.Fatal("the phone's session was refused before the suspension")
	}

	f.store.Accounts[a.ID].Status = account.StatusSuspended
	f.svc.InvalidateAccount(a.ID)
	if _, ok, err := f.svc.Authenticate(ctx, phone.Token); ok || !errors.Is(err, account.ErrSuspended) {
		t.Errorf("the phone's session after the suspension = %v, %v; want ErrSuspended", ok, err)
	}
}

func TestLoggingOutOfThePhoneKeepsThePC(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	a := f.store.AddAccount(account.Account{Email: "bia@exemplo.com"})
	pc := f.sessionFor(t, "bia@exemplo.com")

	qr, err := f.svc.CreateLoginQR(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	phone, err := f.svc.RedeemLoginQR(ctx, qr.Code, "Pixel 8")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Logout(ctx, phone.Token); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.svc.Authenticate(ctx, pc); !ok {
		t.Error("logging out of the phone signed the PC out")
	}
}
