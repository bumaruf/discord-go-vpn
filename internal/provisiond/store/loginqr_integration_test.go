package store

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/config"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// TestLoginQRWithDatabase runs the login QR queries against a real Mongo:
//
//	MONGODB_INTEGRATION=1 MONGODB_URI=mongodb://localhost:27017 go test ./internal/provisiond/store/ -run TestLoginQRWithDatabase
//
// It drops the database vpn_login_qr_test on whatever cluster the URI points to.
func TestLoginQRWithDatabase(t *testing.T) {
	if os.Getenv("MONGODB_INTEGRATION") != "1" || os.Getenv("MONGODB_URI") == "" {
		t.Skip("set MONGODB_INTEGRATION=1 and MONGODB_URI to run the login QR queries against a real database")
	}
	t.Setenv("MONGODB_DB", "vpn_login_qr_test")

	ctx := context.Background()
	m, err := Open(ctx, config.Load())
	if err != nil || m == nil {
		t.Fatalf("opening the database: %v", err)
	}
	defer m.Close(ctx)
	if err := m.db.Drop(ctx); err != nil {
		t.Fatalf("dropping the database: %v", err)
	}

	svc := account.New(account.Options{Store: m, Now: time.Now, Random: rand.Reader})
	a, err := m.CreateAccount(ctx, account.NewAccount{Email: "bia@exemplo.com", Nickname: "bia", Role: account.RoleUser, CreatedAt: time.Now()})
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}

	qr, err := svc.CreateLoginQR(ctx, a.ID)
	if err != nil {
		t.Fatalf("CreateLoginQR: %v", err)
	}

	t.Run("only the hash is stored", func(t *testing.T) {
		var doc bson.M
		if err := m.db.Collection(loginQRsCollection).FindOne(ctx, bson.M{}).Decode(&doc); err != nil {
			t.Fatal(err)
		}
		if doc["_id"] != account.Hash(qr.Code) || doc[fieldAccountID] != a.ID {
			t.Errorf("stored %v, want the code's hash and the account", doc)
		}
		for key, value := range doc {
			if s, ok := value.(string); ok && s == qr.Code {
				t.Errorf("%s holds the code itself", key)
			}
		}
	})

	t.Run("two redeems at once give one session", func(t *testing.T) {
		var wg sync.WaitGroup
		results := make(chan error, 8)
		for range 8 {
			wg.Go(func() {
				_, err := svc.RedeemLoginQR(ctx, qr.Code, "Pixel 8")
				results <- err
			})
		}
		wg.Wait()
		close(results)
		won := 0
		for err := range results {
			switch {
			case err == nil:
				won++
			case errors.Is(err, account.ErrLoginQRGone):
			default:
				t.Errorf("RedeemLoginQR: %v", err)
			}
		}
		if won != 1 {
			t.Errorf("%d redeems got a session, want 1", won)
		}
		if n, _ := m.db.Collection(accountSessionsCollection).CountDocuments(ctx, bson.M{fieldAccountID: a.ID}); n != 1 {
			t.Errorf("%d sessions stored, want 1", n)
		}
	})

	t.Run("an expired code is refused", func(t *testing.T) {
		hash := account.Hash("expired-code")
		now := time.Now()
		if err := m.InsertLoginQR(ctx, account.LoginQR{CodeHash: hash, AccountID: a.ID, CreatedAt: now.Add(-3 * time.Minute), ExpiresAt: now.Add(-time.Minute)}); err != nil {
			t.Fatal(err)
		}
		if q, err := m.TakeLoginQR(ctx, hash, now); q != nil || err != nil {
			t.Errorf("TakeLoginQR of an expired code = %+v, %v; want nil", q, err)
		}
	})
}
