package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/config"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// TestRoomDeviceBlockWithDatabase runs the device block queries the room routes use against a
// real Mongo:
//
//	MONGODB_INTEGRATION=1 MONGODB_URI=mongodb://localhost:27017 go test ./internal/provisiond/store/ -run TestRoomDeviceBlockWithDatabase
//
// It drops the database vpn_devices_test on whatever cluster the URI points to.
func TestRoomDeviceBlockWithDatabase(t *testing.T) {
	if os.Getenv("MONGODB_INTEGRATION") != "1" || os.Getenv("MONGODB_URI") == "" {
		t.Skip("set MONGODB_INTEGRATION=1 and MONGODB_URI to run the device queries against a real database")
	}
	t.Setenv("MONGODB_DB", "vpn_devices_test")

	ctx := context.Background()
	m, err := Open(ctx, config.Load())
	if err != nil || m == nil {
		t.Fatalf("opening the database: %v", err)
	}
	defer m.Close(ctx)
	if err := m.db.Drop(ctx); err != nil {
		t.Fatalf("dropping the database: %v", err)
	}

	account, other := bson.NewObjectID(), bson.NewObjectID()
	pc, adopted := bson.NewObjectID(), bson.NewObjectID()
	if _, err := m.db.Collection(devicesCollection).InsertMany(ctx, []any{
		bson.M{"_id": pc, fieldAccountID: account, fieldName: "PC-Ana", fieldOSUser: "ana", fieldLastSeenAt: time.Now()},
		bson.M{"_id": adopted, fieldInviteID: bson.NewObjectID(), fieldAccountID: account, fieldName: "Notebook-Ana", fieldOSUser: "ana", fieldLastSeenAt: time.Now()},
		bson.M{fieldAccountID: other, fieldName: "pc-ana", fieldOSUser: "ana", fieldLastSeenAt: time.Now()},
	}); err != nil {
		t.Fatal(err)
	}

	blocked, found, err := m.BlockDevice(ctx, pc.Hex(), time.Now())
	if err != nil || !found || blocked.AccountID != account.Hex() || blocked.Label != "PC-Ana" {
		t.Fatalf("BlockDevice = %+v, %v, %v; want the account's PC-Ana", blocked, found, err)
	}

	if _, found, err := m.BlockDevice(ctx, adopted.Hex(), time.Now()); !found || err != nil {
		t.Fatalf("BlockDevice of the adopted device = %v, %v; want found", found, err)
	}

	for _, tc := range []struct {
		account bson.ObjectID
		name    string
		want    bool
	}{
		{account, "pc-ana", true},       // any os user, ignoring case
		{other, "pc-ana", false},        // another account's device of the same name
		{account, "notebook-ana", true}, // a v1 device the account adopted keeps its invite
		{account, "notebook", false},
	} {
		got, err := m.AccountDeviceBlocked(ctx, tc.account.Hex(), tc.name)
		if err != nil || got != tc.want {
			t.Errorf("AccountDeviceBlocked(%s, %q) = %v, %v; want %v", tc.account.Hex(), tc.name, got, err, tc.want)
		}
	}

	if _, found, err := m.BlockDevice(ctx, bson.NewObjectID().Hex(), time.Now()); found || err != nil {
		t.Errorf("BlockDevice of a missing device = %v, %v; want not found", found, err)
	}
}
