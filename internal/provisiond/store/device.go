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

// deviceKey identifies a device: its name and os user, within its account, or within its
// invite for a legacy device. Names compare ignoring case (deviceCollation).
type deviceKey struct {
	invite any // bson.ObjectID, or nil on a device the removed global token left behind
	// anyInvite matches the machine under whichever invite it was registered with.
	anyInvite bool
	// account is set on the key of an account's device, which ignores the invite.
	account *bson.ObjectID
	// legacyOnly matches only devices no account has adopted yet.
	legacyOnly bool
	name       string
	osUser     any // string, or nil when the client sent none
}

// registerDevice records an access of d's device and returns its id, or empty for an invite or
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

// keyOf reports false for an invite or account id that can't exist.
func keyOf(d Device) (deviceKey, bool) {
	key := deviceKey{name: cmp.Or(d.Label, unnamedDevice)}
	if d.AccountID != "" {
		account, err := bson.ObjectIDFromHex(d.AccountID)
		if err != nil {
			return deviceKey{}, false
		}
		key.account = &account
	} else {
		invite, err := bson.ObjectIDFromHex(d.InviteID)
		if err != nil {
			return deviceKey{}, false
		}
		key.invite = invite
	}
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
	for _, candidate := range append([]deviceKey{key}, key.olderKeys()...) {
		found, blocked, err := find(ctx, candidate.filter())
		if err != nil || found {
			return blocked, err
		}
	}
	return false, nil
}

// findOrInsertDevice records the access on the device key matches, or else on one still
// registered under an older key, which the same write brings to key. A device is inserted only
// when no key finds it.
func findOrInsertDevice(ctx context.Context, d Device, key deviceKey, update updateDevice) (string, error) {
	for _, candidate := range append([]deviceKey{key}, key.olderKeys()...) {
		id, err := update(ctx, deviceQuery{filter: candidate.filter(), update: key.adopt(candidate, d)})
		if err != nil || id != "" {
			return id, err
		}
	}
	return update(ctx, deviceQuery{filter: key.filter(), update: key.insert(d), upsert: true})
}

// olderKeys are the keys the same machine may still be registered under, the most specific
// first: devices registered before clients sent an os user have none, and a machine that leased
// through another invite (one revoked or deleted, a global one, or the null invite the removed
// global token left) is still the same machine. Adopting it is what keeps a machine's usage
// history, which is grouped by device id, whole when its invite changes.
func (k deviceKey) olderKeys() []deviceKey {
	if k.account != nil {
		return k.accountOlderKeys()
	}
	older := []deviceKey{}
	if k.osUser != nil {
		older = append(older, deviceKey{invite: k.invite, name: k.name})
	}
	older = append(older, deviceKey{anyInvite: true, name: k.name, osUser: k.osUser})
	if k.osUser != nil {
		older = append(older, deviceKey{anyInvite: true, name: k.name})
	}
	return older
}

// accountOlderKeys are those of an account's device: the same account without an os user, then
// the machine as a legacy device under any invite, which the account adopts on its first lease.
func (k deviceKey) accountOlderKeys() []deviceKey {
	older := []deviceKey{}
	if k.osUser != nil {
		older = append(older, deviceKey{account: k.account, name: k.name})
	}
	older = append(older, deviceKey{anyInvite: true, legacyOnly: true, name: k.name, osUser: k.osUser})
	if k.osUser != nil {
		older = append(older, deviceKey{anyInvite: true, legacyOnly: true, name: k.name})
	}
	return older
}

// adopt records the access and fills in what older lacks of k, so the next lease finds the
// device by k itself. Adopting k is only recording the access.
func (k deviceKey) adopt(older deviceKey, d Device) bson.M {
	update := deviceAccess(d)
	set := update["$set"].(bson.M)
	switch {
	case k.account != nil && older.account == nil:
		set[fieldAccountID] = *k.account
	case k.account == nil && older.anyInvite:
		set[fieldInviteID] = k.invite
	}
	if older.osUser == nil && k.osUser != nil {
		set[fieldOSUser] = k.osUser
	}
	return update
}

func (k deviceKey) insert(d Device) bson.M {
	insert := deviceAccess(d)
	onInsert := bson.M{
		fieldInviteID:  k.invite,
		fieldName:      k.name,
		fieldOSUser:    k.osUser,
		fieldFirstIP:   d.Origin,
		fieldCreatedAt: d.LastSeenAt,
	}
	if k.account != nil {
		onInsert[fieldAccountID] = *k.account
	}
	insert["$setOnInsert"] = onInsert
	return insert
}

// filter also matches a missing field where the key part is nil.
func (k deviceKey) filter() bson.M {
	filter := bson.M{fieldName: k.name, fieldOSUser: k.osUser}
	switch {
	case k.account != nil:
		filter[fieldAccountID] = *k.account
	case !k.anyInvite:
		filter[fieldInviteID] = k.invite
	}
	if k.legacyOnly {
		filter[fieldAccountID] = nil
	}
	return filter
}

// deviceAccess sets the last access and counts it.
func deviceAccess(d Device) bson.M {
	set := bson.M{fieldLastIP: d.Origin, fieldLastSeenAt: d.LastSeenAt}
	return bson.M{"$set": set, "$inc": bson.M{fieldAccessCount: 1}}
}
