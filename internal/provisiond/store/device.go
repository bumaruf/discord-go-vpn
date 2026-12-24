package store

import (
	"cmp"
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// errDuplicateDevice means a device write hit the devices' unique index, which the panel creates.
var errDuplicateDevice = errors.New("duplicate device")

// deviceQuery is one find-and-update on the devices collection.
type deviceQuery struct {
	filter bson.M
	update bson.M
	upsert bool
}

// updateDevice runs q and returns the id of the device it updated or inserted, or empty when
// nothing matched.
type updateDevice func(ctx context.Context, q deviceQuery) (id string, err error)

// deviceKey identifies a device: its name and os user, within its account. Names compare
// ignoring case (deviceCollation).
type deviceKey struct {
	account bson.ObjectID
	name    string
	osUser  any // string, or nil when the client sent none
}

// registerDevice records an access of d's device and returns its id, or empty for an
// account id that can't exist.
func registerDevice(ctx context.Context, d Device, update updateDevice) (string, error) {
	key, ok := keyOf(d)
	if !ok {
		return "", nil
	}

	id, err := findOrInsertDevice(ctx, d, key, update)
	if errors.Is(err, errDuplicateDevice) {
		// A concurrent lease of the same device wrote it first.
		id, err = update(ctx, deviceQuery{filter: key.filter(), update: deviceAccess(d)})
		if err == nil && id == "" {
			err = errors.New("the device that conflicted with the write wasn't found")
		}
	}
	return id, err
}

// keyOf reports false for an account id that can't exist.
func keyOf(d Device) (deviceKey, bool) {
	account, err := bson.ObjectIDFromHex(d.AccountID)
	if err != nil {
		return deviceKey{}, false
	}
	key := deviceKey{account: account, name: cmp.Or(d.Label, unnamedDevice)}
	if d.OSUser != "" {
		key.osUser = d.OSUser
	}
	return key, true
}

// findDevice reports whether a device matches filter and whether that device is blocked.
type findDevice func(ctx context.Context, filter bson.M) (found, blocked bool, err error)

// deviceBlocked looks the device up by the same keys, in the same order, as findOrInsertDevice,
// so the answer is about the device the lease would be recorded on. A device no key finds is
// new, and not blocked.
func deviceBlocked(ctx context.Context, d Device, find findDevice) (bool, error) {
	key, ok := keyOf(d)
	if !ok {
		return false, nil
	}
	for _, candidate := range key.candidates() {
		found, blocked, err := find(ctx, candidate.filter())
		if err != nil || found {
			return blocked, err
		}
	}
	return false, nil
}

// findOrInsertDevice records the access on the device key matches, or else on the same one
// registered without an os user, which the same write fills in. A device is inserted only when
// neither is there.
func findOrInsertDevice(ctx context.Context, d Device, key deviceKey, update updateDevice) (string, error) {
	for _, candidate := range key.candidates() {
		id, err := update(ctx, deviceQuery{filter: candidate.filter(), update: key.adopt(candidate, d)})
		if err != nil || id != "" {
			return id, err
		}
	}
	return update(ctx, deviceQuery{filter: key.filter(), update: key.insert(d), upsert: true})
}

// candidates are the keys the device may be registered under: k, then k without its os user,
// from a lease whose client couldn't tell it.
func (k deviceKey) candidates() []deviceKey {
	if k.osUser == nil {
		return []deviceKey{k}
	}
	return []deviceKey{k, {account: k.account, name: k.name}}
}

// adopt records the access and fills in the os user found lacks, so the next lease finds the
// device by k itself.
func (k deviceKey) adopt(found deviceKey, d Device) bson.M {
	update := deviceAccess(d)
	if found.osUser == nil && k.osUser != nil {
		update["$set"].(bson.M)[fieldOSUser] = k.osUser
	}
	return update
}

func (k deviceKey) insert(d Device) bson.M {
	insert := deviceAccess(d)
	insert["$setOnInsert"] = bson.M{
		fieldAccountID: k.account,
		fieldName:      k.name,
		fieldOSUser:    k.osUser,
		fieldFirstIP:   d.Origin,
		fieldCreatedAt: d.LastSeenAt,
	}
	return insert
}

// filter also matches a missing os user where k has none.
func (k deviceKey) filter() bson.M {
	return bson.M{fieldAccountID: k.account, fieldName: k.name, fieldOSUser: k.osUser}
}

// deviceAccess sets the last access and counts it. An access without an app version empties the
// stored one, which that machine no longer runs.
func deviceAccess(d Device) bson.M {
	set := bson.M{fieldLastIP: d.Origin, fieldLastSeenAt: d.LastSeenAt, fieldAppVersion: d.AppVersion}
	return bson.M{"$set": set, "$inc": bson.M{fieldAccessCount: 1}}
}
