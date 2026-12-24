package store

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/config"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// TestPanelDataWithDatabase runs the panel's queries against a real Mongo, with documents
// written the way the collector and the routes write them:
//
//	MONGODB_INTEGRATION=1 MONGODB_URI=mongodb://localhost:27017 go test ./internal/provisiond/store/ -run TestPanelDataWithDatabase
//
// It drops the database vpn_panel_test on whatever cluster the URI points to.
func TestPanelDataWithDatabase(t *testing.T) {
	if os.Getenv("MONGODB_INTEGRATION") != "1" {
		t.Skip("set MONGODB_INTEGRATION=1 and MONGODB_URI to run the panel queries against a real database")
	}
	if os.Getenv("MONGODB_URI") == "" {
		t.Skip("MONGODB_INTEGRATION=1 needs MONGODB_URI")
	}
	t.Setenv("MONGODB_DB", "vpn_panel_test")

	ctx := context.Background()
	m, err := Open(ctx, config.Load())
	if err != nil || m == nil {
		t.Fatalf("opening the database: %v", err)
	}
	defer m.Close(ctx)
	if err := m.db.Drop(ctx); err != nil {
		t.Fatalf("dropping the database: %v", err)
	}

	day := func(d int) time.Time { return time.Date(2026, 9, d, 12, 0, 0, 0, time.UTC) }
	mustInsert := func(collection string, docs ...any) {
		t.Helper()
		if _, err := m.db.Collection(collection).InsertMany(ctx, docs); err != nil {
			t.Fatalf("seeding %s: %v", collection, err)
		}
	}

	older, newer := bson.NewObjectID(), bson.NewObjectID()
	mustInsert(invitesCollection,
		bson.M{"_id": older, fieldLabel: "ana", fieldKind: InviteIndividual, fieldCode: "SHADE-AAAA-AAAA-AAAA", fieldStatus: InviteRevoked, fieldCreatedAt: day(1), fieldMaxSignups: 1, fieldSignupCount: 1},
		// A signup link from before access keys.
		bson.M{fieldLabel: "link", fieldKind: InviteGlobal, fieldCode: "k7qm4xa2pz", fieldStatus: InviteActive, fieldCreatedAt: day(3)},
		bson.M{"_id": newer, fieldLabel: "Família", fieldKind: InviteGlobal, fieldCode: "SHADE-RE5T-SMNJ-H8QB", fieldStatus: InviteActive, fieldCreatedAt: day(2)},
	)
	owner := bson.NewObjectID()
	mustInsert(devicesCollection,
		bson.M{fieldAccountID: owner, fieldName: "PC-ANA", fieldOSUser: "ana", fieldAppVersion: "v2.1.0", fieldLastIP: "203.0.113.7", fieldCreatedAt: day(1), fieldLastSeenAt: day(3), fieldAccessCount: 4},
		bson.M{fieldAccountID: owner, fieldName: "CELULAR", fieldCreatedAt: day(1), fieldLastSeenAt: day(2), fieldAccessCount: 1},
		// Left behind by a v1 token: no account.
		bson.M{fieldName: "", fieldCreatedAt: day(1), fieldLastSeenAt: day(1), fieldAccessCount: 1},
	)

	t.Run("invites, newest first", func(t *testing.T) {
		invites, err := m.ListInvites(ctx, 100)
		if err != nil {
			t.Fatal(err)
		}
		one := 1
		want := []InviteSummary{
			{ID: newer.Hex(), Label: "Família", Kind: InviteGlobal, Code: "SHADE-RE5T-SMNJ-H8QB", Status: InviteActive, CreatedAt: day(2)},
			{ID: older.Hex(), Label: "ana", Kind: InviteIndividual, Code: "SHADE-AAAA-AAAA-AAAA", Status: InviteRevoked, CreatedAt: day(1), MaxSignups: &one, SignupCount: 1},
		}
		if !reflect.DeepEqual(invites, want) {
			t.Errorf("invites = %+v\nwant %+v", invites, want)
		}
	})

	t.Run("the accounts' devices, most recently seen first", func(t *testing.T) {
		devices, err := m.ListDevices(ctx, 500)
		if err != nil {
			t.Fatal(err)
		}
		if len(devices) != 2 {
			t.Fatalf("devices = %d, want 2", len(devices))
		}
		first := devices[0]
		if first.Name != "PC-ANA" || first.AccountID != owner.Hex() || first.OSUser != "ana" || first.AppVersion != "v2.1.0" || first.LastIP != "203.0.113.7" ||
			!first.LastSeenAt.Equal(day(3)) || first.AccessCount != 4 {
			t.Errorf("first device = %+v", first)
		}
	})

	t.Run("usage by day, of the server and of one device", func(t *testing.T) {
		// The collector writes these with $inc from uint64 counters.
		for _, u := range []DailyUsage{
			{Identity: "dev1", Day: "2026-08-31", RxBytes: 999, TxBytes: 999},
			{Identity: "dev1", Day: "2026-09-01", RxBytes: 100, TxBytes: 10},
			{Identity: "dev2", Day: "2026-09-01", RxBytes: 50, TxBytes: 5},
			{Identity: "dev2", Day: "2026-09-02", RxBytes: 7, TxBytes: 1},
		} {
			if err := m.AddDailyUsage(ctx, u); err != nil {
				t.Fatal(err)
			}
		}

		server, err := m.UsageByDay(ctx, "2026-09-01", "")
		if err != nil {
			t.Fatal(err)
		}
		if want := []DayUsage{{"2026-09-01", 150, 15}, {"2026-09-02", 7, 1}}; !reflect.DeepEqual(server, want) {
			t.Errorf("server usage = %v, want %v", server, want)
		}

		device, err := m.UsageByDay(ctx, "2026-09-01", "dev2")
		if err != nil {
			t.Fatal(err)
		}
		if want := []DayUsage{{"2026-09-01", 50, 5}, {"2026-09-02", 7, 1}}; !reflect.DeepEqual(device, want) {
			t.Errorf("device usage = %v, want %v", device, want)
		}
	})

	t.Run("usage by account, the largest total first", func(t *testing.T) {
		ana, bia := bson.NewObjectID(), bson.NewObjectID()
		laptop, phone, desktop, orphan := bson.NewObjectID(), bson.NewObjectID(), bson.NewObjectID(), bson.NewObjectID()
		mustInsert(devicesCollection,
			bson.M{"_id": laptop, fieldAccountID: ana, fieldName: "NOTE"},
			bson.M{"_id": phone, fieldAccountID: ana, fieldName: "FONE"},
			bson.M{"_id": desktop, fieldAccountID: bia, fieldName: "PC"},
			bson.M{"_id": orphan, fieldName: "V1"},
		)
		for _, u := range []DailyUsage{
			{Identity: laptop.Hex(), Day: "2026-10-01", RxBytes: 100, TxBytes: 10},
			{Identity: laptop.Hex(), Day: "2026-10-02", RxBytes: 100, TxBytes: 10},
			{Identity: phone.Hex(), Day: "2026-10-02", RxBytes: 1, TxBytes: 2},
			{Identity: desktop.Hex(), Day: "2026-10-01", RxBytes: 5, TxBytes: 5_000_000_000},
			// Before the period.
			{Identity: laptop.Hex(), Day: "2026-09-30", RxBytes: 9_000_000_000, TxBytes: 0},
			// Of no account: a v1 device, one that is gone and a peer never registered.
			{Identity: orphan.Hex(), Day: "2026-10-01", RxBytes: 999, TxBytes: 999},
			{Identity: bson.NewObjectID().Hex(), Day: "2026-10-01", RxBytes: 999, TxBytes: 999},
			{Identity: "peer:abcdefghij…", Day: "2026-10-01", RxBytes: 999, TxBytes: 999},
		} {
			if err := m.AddDailyUsage(ctx, u); err != nil {
				t.Fatal(err)
			}
		}

		accounts, err := m.UsageByAccount(ctx, "2026-10-01")
		if err != nil {
			t.Fatal(err)
		}
		if want := []AccountUsage{{bia.Hex(), 5, 5_000_000_000}, {ana.Hex(), 201, 22}}; !reflect.DeepEqual(accounts, want) {
			t.Errorf("usage by account = %v, want %v", accounts, want)
		}
	})

	t.Run("delete an invite", func(t *testing.T) {
		for _, want := range []bool{true, false} {
			if ok, err := m.DeleteInvite(ctx, older.Hex()); err != nil || ok != want {
				t.Errorf("DeleteInvite = %v, %v; want %v", ok, err, want)
			}
		}
	})

	t.Run("audit entry", func(t *testing.T) {
		if err := m.InsertAudit(ctx, AuditEntry{ActorID: "admin", Action: "revoke_invite", Target: "invite1", OK: false, Detail: "timeout", At: day(5)}); err != nil {
			t.Fatal(err)
		}
		var doc bson.M
		if err := m.db.Collection(auditLogCollection).FindOne(ctx, bson.M{}).Decode(&doc); err != nil {
			t.Fatal(err)
		}
		if doc[fieldResult] != auditError || doc[fieldAction] != "revoke_invite" || doc[fieldActorID] != "admin" {
			t.Errorf("audit doc = %v", doc)
		}
	})

	t.Run("the audit log, newest first, by page and filter", func(t *testing.T) {
		if err := m.db.Collection(auditLogCollection).Drop(ctx); err != nil {
			t.Fatal(err)
		}
		entries := []AuditEntry{
			{ActorID: "admin", Action: "block_device", Target: "dev1", OK: true, Detail: "ok", At: day(1)},
			{ActorID: "admin", Action: "unblock_device", Target: "dev1", OK: false, Detail: "timeout", At: day(2)},
			{ActorID: "admin", Action: "block_device", Target: "dev2", OK: true, Detail: "", At: day(3)},
		}
		for _, e := range entries {
			if err := m.InsertAudit(ctx, e); err != nil {
				t.Fatal(err)
			}
		}
		list := func(q AuditQuery) []AuditEntry {
			t.Helper()
			got, err := m.ListAudit(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		// Compares without the ids Mongo gave and the location it reads times in.
		assertEntries := func(got []AuditEntry, want ...AuditEntry) {
			t.Helper()
			plain := make([]AuditEntry, len(got))
			for i, e := range got {
				e.ID, e.At = "", e.At.UTC()
				plain[i] = e
			}
			if len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(plain, want)) {
				t.Errorf("entries = %+v\nwant %+v", plain, want)
			}
		}

		first := list(AuditQuery{Limit: 2})
		assertEntries(first, entries[2], entries[1])
		assertEntries(list(AuditQuery{Limit: 2, Before: first[1].ID}), entries[0])
		assertEntries(list(AuditQuery{Limit: 10, Actions: []string{"block_device"}}), entries[2], entries[0])
		assertEntries(list(AuditQuery{Limit: 10, Targets: []string{"dev1", "other"}}), entries[1], entries[0])
		assertEntries(list(AuditQuery{Limit: 10, Actions: []string{"delete_room"}}))
		newest := first[0].ID
		assertEntries(list(AuditQuery{Limit: 10, Before: newest, Actions: []string{"block_device"}}), entries[0])
		assertEntries(list(AuditQuery{Limit: 10, Before: newest, Targets: []string{"dev2"}}))
	})
}
