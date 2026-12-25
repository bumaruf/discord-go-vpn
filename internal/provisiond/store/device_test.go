package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var deviceTestTime = time.Date(2026, 9, 12, 12, 0, 0, 0, time.UTC)

const deviceTestAccount = "65f1a2b3c4d5e6f7a8b9c0d1"

type deviceReply struct {
	id  string
	err error
}

// fakeDevices records each query and answers it with the next reply, or with no match once
// the replies run out.
type fakeDevices struct {
	replies []deviceReply
	queries []deviceQuery
}

func (f *fakeDevices) update(_ context.Context, q deviceQuery) (string, error) {
	f.queries = append(f.queries, q)
	if len(f.replies) == 0 {
		return "", nil
	}
	r := f.replies[0]
	f.replies = f.replies[1:]
	return r.id, r.err
}

func TestRegisterDevice(t *testing.T) {
	accountOID, err := bson.ObjectIDFromHex(deviceTestAccount)
	if err != nil {
		t.Fatal(err)
	}
	errStore := errors.New("server selection error")

	access := func(set bson.M) bson.M {
		s := bson.M{fieldLastIP: "198.51.100.7", fieldLastSeenAt: deviceTestTime, fieldAppVersion: "v2.1.0"}
		for k, v := range set {
			s[k] = v
		}
		return bson.M{"$set": s, "$inc": bson.M{fieldAccessCount: 1}}
	}
	insert := func(accountID bson.ObjectID, name string, osUser any) bson.M {
		u := access(nil)
		u["$setOnInsert"] = bson.M{
			fieldAccountID: accountID,
			fieldName:      name,
			fieldOSUser:    osUser,
			fieldFirstIP:   "198.51.100.7",
			fieldCreatedAt: deviceTestTime,
		}
		return u
	}
	inAccount := func(filter bson.M) bson.M {
		filter[fieldAccountID] = accountOID
		return filter
	}

	cases := []struct {
		name    string
		device  Device
		replies []deviceReply
		want    []deviceQuery
		wantID  string
		wantErr bool
	}{
		{
			name:    "a lease without an os user looks the device up by account, name and a null os user",
			device:  Device{AccountID: deviceTestAccount, Label: "laptop"},
			replies: []deviceReply{{id: "d1"}},
			want: []deviceQuery{
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: nil}), update: access(nil)},
			},
			wantID: "d1",
		},
		{
			name:   "a lease without an account registers nothing",
			device: Device{Label: "laptop", OSUser: "ana"},
		},
		{
			name:   "an invalid account id registers nothing",
			device: Device{AccountID: "not-an-object-id", Label: "laptop", OSUser: "ana"},
		},
		{
			name:    "an os user found by the exact match records the access",
			device:  Device{AccountID: deviceTestAccount, Label: "laptop", OSUser: "ana"},
			replies: []deviceReply{{id: "d1"}},
			want: []deviceQuery{
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: "ana"}), update: access(nil)},
			},
			wantID: "d1",
		},
		{
			name:    "a new os user fills in the account's device of that name without one",
			device:  Device{AccountID: deviceTestAccount, Label: "laptop", OSUser: "ana"},
			replies: []deviceReply{{}, {id: "d2"}},
			want: []deviceQuery{
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: "ana"}), update: access(nil)},
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: nil}), update: access(bson.M{fieldOSUser: "ana"})},
			},
			wantID: "d2",
		},
		{
			name:    "inserts when no key finds a device",
			device:  Device{AccountID: deviceTestAccount, Label: "laptop", OSUser: "ana"},
			replies: []deviceReply{{}, {}, {id: "d6"}},
			want: []deviceQuery{
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: "ana"}), update: access(nil)},
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: nil}), update: access(bson.M{fieldOSUser: "ana"})},
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: "ana"}), update: insert(accountOID, "laptop", "ana"), upsert: true},
			},
			wantID: "d6",
		},
		{
			name:    "a concurrent insert is re-read once",
			device:  Device{AccountID: deviceTestAccount, Label: "laptop"},
			replies: []deviceReply{{}, {err: errDuplicateDevice}, {id: "d7"}},
			want: []deviceQuery{
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: nil}), update: access(nil)},
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: nil}), update: insert(accountOID, "laptop", nil), upsert: true},
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: nil}), update: access(nil)},
			},
			wantID: "d7",
		},
		{
			name:    "a duplicate from adoption is re-read once too",
			device:  Device{AccountID: deviceTestAccount, Label: "laptop", OSUser: "ana"},
			replies: []deviceReply{{}, {err: errDuplicateDevice}, {id: "d8"}},
			want: []deviceQuery{
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: "ana"}), update: access(nil)},
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: nil}), update: access(bson.M{fieldOSUser: "ana"})},
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: "ana"}), update: access(nil)},
			},
			wantID: "d8",
		},
		{
			name:    "a re-read that finds nothing fails",
			device:  Device{AccountID: deviceTestAccount, Label: "laptop"},
			replies: []deviceReply{{}, {err: errDuplicateDevice}, {}, {id: "never asked"}},
			want: []deviceQuery{
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: nil}), update: access(nil)},
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: nil}), update: insert(accountOID, "laptop", nil), upsert: true},
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: nil}), update: access(nil)},
			},
			wantErr: true,
		},
		{
			name:    "a store error stops the registration",
			device:  Device{AccountID: deviceTestAccount, Label: "laptop", OSUser: "ana"},
			replies: []deviceReply{{err: errStore}},
			want: []deviceQuery{
				{filter: inAccount(bson.M{fieldName: "laptop", fieldOSUser: "ana"}), update: access(nil)},
			},
			wantErr: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.device.Origin = "198.51.100.7"
			c.device.LastSeenAt = deviceTestTime
			c.device.AppVersion = "v2.1.0"
			devices := &fakeDevices{replies: c.replies}

			id, err := registerDevice(context.Background(), c.device, devices.update)
			if (err != nil) != c.wantErr || id != c.wantID {
				t.Errorf("registerDevice() = %q, %v; want %q, error %v", id, err, c.wantID, c.wantErr)
			}
			if !reflect.DeepEqual(devices.queries, c.want) {
				t.Errorf("queries:\n got %+v\nwant %+v", devices.queries, c.want)
			}
		})
	}
}

func TestAnAccessWithoutAnAppVersionClearsTheStoredOne(t *testing.T) {
	devices := &fakeDevices{replies: []deviceReply{{id: "d1"}}}
	if _, err := registerDevice(context.Background(), Device{AccountID: deviceTestAccount, Label: "laptop"}, devices.update); err != nil {
		t.Fatal(err)
	}
	set := devices.queries[0].update["$set"].(bson.M)
	if version, written := set[fieldAppVersion]; !written || version != "" {
		t.Errorf("the access sets %v, want %s emptied", set, fieldAppVersion)
	}
}

func TestDeviceBlocked(t *testing.T) {
	accountOID, err := bson.ObjectIDFromHex(deviceTestAccount)
	if err != nil {
		t.Fatal(err)
	}
	device := Device{AccountID: deviceTestAccount, Label: "laptop", OSUser: "ana"}
	exact := bson.M{fieldAccountID: accountOID, fieldName: "laptop", fieldOSUser: "ana"}
	withoutOSUser := bson.M{fieldAccountID: accountOID, fieldName: "laptop", fieldOSUser: nil}
	errStore := errors.New("server selection error")

	type reply struct {
		found, blocked bool
		err            error
	}
	cases := []struct {
		name        string
		device      Device
		replies     []reply
		wantBlocked bool
		wantErr     error
		wantFilters []bson.M
	}{
		{"the device its own key finds decides", device, []reply{{found: true, blocked: true}}, true, nil, []bson.M{exact}},
		{"an unblocked device stops the search", device, []reply{{found: true}}, false, nil, []bson.M{exact}},
		{"a device without an os user decides when its own key finds none", device,
			[]reply{{}, {found: true, blocked: true}}, true, nil, []bson.M{exact, withoutOSUser}},
		{"a new device is not blocked", device, nil, false, nil, []bson.M{
			exact, withoutOSUser,
		}},
		{"a failed lookup is an error", device, []reply{{err: errStore}}, false, errStore, []bson.M{exact}},
		{"an account id no account can have is not looked up", Device{AccountID: "nope", Label: "laptop"}, nil, false, nil, nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			replies := c.replies
			var filters []bson.M
			find := func(_ context.Context, filter bson.M) (bool, bool, error) {
				filters = append(filters, filter)
				if len(replies) == 0 {
					return false, false, nil
				}
				r := replies[0]
				replies = replies[1:]
				return r.found, r.blocked, r.err
			}

			blocked, err := deviceBlocked(context.Background(), c.device, find)
			if blocked != c.wantBlocked || !errors.Is(err, c.wantErr) {
				t.Errorf("deviceBlocked = %v, %v; want %v, %v", blocked, err, c.wantBlocked, c.wantErr)
			}
			if !reflect.DeepEqual(filters, c.wantFilters) {
				t.Errorf("filters = %v, want %v", filters, c.wantFilters)
			}
		})
	}
}
