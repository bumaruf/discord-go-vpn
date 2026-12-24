package store

import (
	"context"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/accesskey"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// PanelData is what the panel reads and writes through provisiond, which keeps the only pool of
// connections to the database.
type PanelData interface {
	// ListInvites returns the newest invites first.
	ListInvites(ctx context.Context, limit int) ([]InviteSummary, error)
	// ListDevices returns the accounts' devices, the most recently seen first.
	ListDevices(ctx context.Context, limit int) ([]DeviceSummary, error)
	// UsageByDay sums the daily usage from day from on, oldest day first: of every device, or of
	// one when identity isn't empty. Days without traffic are absent.
	UsageByDay(ctx context.Context, from, identity string) ([]DayUsage, error)
	// UsageByAccount sums the daily usage of each account's devices from day from on, the largest
	// total first. Usage no account owns is left out.
	UsageByAccount(ctx context.Context, from string) ([]AccountUsage, error)
	// DeleteInvite returns false when no invite has the id.
	DeleteInvite(ctx context.Context, inviteID string) (bool, error)
	InsertAudit(ctx context.Context, entry AuditEntry) error
	// ListAudit returns the newest entries first.
	ListAudit(ctx context.Context, query AuditQuery) ([]AuditEntry, error)
}

type InviteSummary struct {
	ID        string
	Label     string
	Kind      string
	Status    string
	CreatedAt time.Time
	// Code is the access key, kept readable so the panel can copy it again.
	Code        string
	MaxSignups  *int
	SignupCount int
	ExpiresAt   *time.Time
}

type DeviceSummary struct {
	ID          string
	AccountID   string
	Name        string
	OSUser      string
	AppVersion  string // empty when the last access brought none
	LastIP      string
	CreatedAt   time.Time
	LastSeenAt  time.Time
	AccessCount int
	BlockedAt   *time.Time // nil unless the admin blocked it
}

type DayUsage struct {
	Day     string
	RxBytes int64
	TxBytes int64
}

type AccountUsage struct {
	AccountID string
	RxBytes   int64
	TxBytes   int64
}

type AuditEntry struct {
	ID      string // given by the database
	ActorID string
	Action  string
	Target  string
	OK      bool
	Detail  string
	At      time.Time
}

// AuditQuery picks a page of the audit log. An empty filter matches every entry.
type AuditQuery struct {
	Limit   int
	Before  string // an entry's id: only older ones
	Actions []string
	Targets []string
}

// panelReadTimeout bounds a panel query: the admin is waiting on the page.
const panelReadTimeout = 5 * time.Second

func (m *Mongo) ListInvites(ctx context.Context, limit int) ([]InviteSummary, error) {
	ctx, cancel := context.WithTimeout(ctx, panelReadTimeout)
	defer cancel()

	cursor, err := m.db.Collection(invitesCollection).Find(ctx,
		// The signup links from before access keys have a code too, which opens nothing.
		bson.M{fieldCode: bson.M{"$regex": "^" + accesskey.Prefix}},
		options.Find().SetSort(bson.D{{Key: fieldCreatedAt, Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	var docs []struct {
		ID          bson.ObjectID `bson:"_id"`
		Label       string        `bson:"label"`
		Kind        string        `bson:"kind"`
		Status      string        `bson:"status"`
		CreatedAt   time.Time     `bson:"createdAt"`
		Code        string        `bson:"code"`
		MaxSignups  *int          `bson:"maxSignups"`
		SignupCount int           `bson:"signupCount"`
		ExpiresAt   *time.Time    `bson:"expiresAt"`
	}
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}

	invites := make([]InviteSummary, len(docs))
	for i, d := range docs {
		invites[i] = InviteSummary{
			ID:          d.ID.Hex(),
			Label:       d.Label,
			Kind:        d.Kind,
			Status:      d.Status,
			CreatedAt:   d.CreatedAt,
			Code:        d.Code,
			MaxSignups:  d.MaxSignups,
			SignupCount: d.SignupCount,
			ExpiresAt:   d.ExpiresAt,
		}
	}
	return invites, nil
}

func (m *Mongo) ListDevices(ctx context.Context, limit int) ([]DeviceSummary, error) {
	ctx, cancel := context.WithTimeout(ctx, panelReadTimeout)
	defer cancel()

	cursor, err := m.db.Collection(devicesCollection).Find(ctx,
		// The devices v1 tokens left keep only their usage history.
		bson.M{fieldAccountID: bson.M{"$ne": nil}},
		options.Find().SetSort(bson.D{{Key: fieldLastSeenAt, Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	var docs []struct {
		ID          bson.ObjectID `bson:"_id"`
		AccountID   bson.ObjectID `bson:"accountId"`
		Name        string        `bson:"name"`
		OSUser      *string       `bson:"osUser"`
		AppVersion  string        `bson:"appVersion"`
		LastIP      string        `bson:"lastIp"`
		CreatedAt   time.Time     `bson:"createdAt"`
		LastSeenAt  time.Time     `bson:"lastSeenAt"`
		AccessCount int           `bson:"accessCount"`
		BlockedAt   *time.Time    `bson:"blockedAt"`
	}
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}

	devices := make([]DeviceSummary, len(docs))
	for i, d := range docs {
		devices[i] = DeviceSummary{
			ID:          d.ID.Hex(),
			AccountID:   d.AccountID.Hex(),
			Name:        d.Name,
			AppVersion:  d.AppVersion,
			LastIP:      d.LastIP,
			CreatedAt:   d.CreatedAt,
			LastSeenAt:  d.LastSeenAt,
			AccessCount: d.AccessCount,
			BlockedAt:   d.BlockedAt,
		}
		if d.OSUser != nil {
			devices[i].OSUser = *d.OSUser
		}
	}
	return devices, nil
}

func (m *Mongo) UsageByDay(ctx context.Context, from, identity string) ([]DayUsage, error) {
	ctx, cancel := context.WithTimeout(ctx, panelReadTimeout)
	defer cancel()

	match := bson.M{fieldDay: bson.M{"$gte": from}}
	if identity != "" {
		match[fieldIdentity] = identity
	}
	cursor, err := m.db.Collection(dailyUsageCollection).Aggregate(ctx, bson.A{
		bson.M{"$match": match},
		bson.M{"$group": bson.M{
			"_id":        "$" + fieldDay,
			fieldRxBytes: bson.M{"$sum": "$" + fieldRxBytes},
			fieldTxBytes: bson.M{"$sum": "$" + fieldTxBytes},
		}},
		bson.M{"$sort": bson.M{"_id": 1}},
	})
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Day     string `bson:"_id"`
		RxBytes int64  `bson:"rxBytes"`
		TxBytes int64  `bson:"txBytes"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, err
	}

	days := make([]DayUsage, len(rows))
	for i, r := range rows {
		days[i] = DayUsage(r)
	}
	return days, nil
}

func (m *Mongo) UsageByAccount(ctx context.Context, from string) ([]AccountUsage, error) {
	ctx, cancel := context.WithTimeout(ctx, panelReadTimeout)
	defer cancel()

	sumUsage := func(by any) bson.M {
		return bson.M{"$group": bson.M{
			"_id":        by,
			fieldRxBytes: bson.M{"$sum": "$" + fieldRxBytes},
			fieldTxBytes: bson.M{"$sum": "$" + fieldTxBytes},
		}}
	}
	cursor, err := m.db.Collection(dailyUsageCollection).Aggregate(ctx, bson.A{
		bson.M{"$match": bson.M{fieldDay: bson.M{"$gte": from}}},
		// By device first, so each one is looked up once.
		sumUsage("$" + fieldIdentity),
		// The identity of a peer without a device is no id, and becomes null.
		bson.M{"$set": bson.M{fieldDeviceID: bson.M{"$convert": bson.M{
			"input": "$_id", "to": "objectId", "onError": nil, "onNull": nil,
		}}}},
		bson.M{"$lookup": bson.M{
			"from": devicesCollection, "localField": fieldDeviceID, "foreignField": "_id", "as": "device",
		}},
		bson.M{"$unwind": "$device"},
		bson.M{"$match": bson.M{"device." + fieldAccountID: bson.M{"$ne": nil}}},
		sumUsage("$device." + fieldAccountID),
		bson.M{"$set": bson.M{"total": bson.M{"$add": bson.A{"$" + fieldRxBytes, "$" + fieldTxBytes}}}},
		bson.M{"$sort": bson.D{{Key: "total", Value: -1}, {Key: "_id", Value: 1}}},
	})
	if err != nil {
		return nil, err
	}
	var rows []struct {
		AccountID bson.ObjectID `bson:"_id"`
		RxBytes   int64         `bson:"rxBytes"`
		TxBytes   int64         `bson:"txBytes"`
	}
	if err := cursor.All(ctx, &rows); err != nil {
		return nil, err
	}

	accounts := make([]AccountUsage, len(rows))
	for i, r := range rows {
		accounts[i] = AccountUsage{AccountID: r.AccountID.Hex(), RxBytes: r.RxBytes, TxBytes: r.TxBytes}
	}
	return accounts, nil
}

func (m *Mongo) DeleteInvite(ctx context.Context, inviteID string) (bool, error) {
	oid, err := bson.ObjectIDFromHex(inviteID)
	if err != nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	res, err := m.db.Collection(invitesCollection).DeleteOne(ctx, bson.M{"_id": oid})
	if err != nil {
		return false, err
	}
	return res.DeletedCount == 1, nil
}

func (m *Mongo) InsertAudit(ctx context.Context, e AuditEntry) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	result := auditError
	if e.OK {
		result = auditOK
	}
	_, err := m.db.Collection(auditLogCollection).InsertOne(ctx, bson.M{
		fieldActorID: e.ActorID,
		fieldAction:  e.Action,
		fieldTarget:  e.Target,
		fieldAt:      e.At,
		fieldResult:  result,
		fieldDetail:  e.Detail,
	})
	return err
}

func (m *Mongo) ListAudit(ctx context.Context, q AuditQuery) ([]AuditEntry, error) {
	filter := bson.M{}
	if q.Before != "" {
		before, err := bson.ObjectIDFromHex(q.Before)
		if err != nil {
			return nil, err
		}
		filter["_id"] = bson.M{"$lt": before}
	}
	if len(q.Actions) > 0 {
		filter[fieldAction] = bson.M{"$in": q.Actions}
	}
	if len(q.Targets) > 0 {
		filter[fieldTarget] = bson.M{"$in": q.Targets}
	}

	ctx, cancel := context.WithTimeout(ctx, panelReadTimeout)
	defer cancel()

	// The driver makes the ids in this process, in time order.
	cursor, err := m.db.Collection(auditLogCollection).Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "_id", Value: -1}}).SetLimit(int64(q.Limit)))
	if err != nil {
		return nil, err
	}
	var docs []struct {
		ID      bson.ObjectID `bson:"_id"`
		ActorID string        `bson:"actorId"`
		Action  string        `bson:"action"`
		Target  string        `bson:"target"`
		At      time.Time     `bson:"at"`
		Result  string        `bson:"result"`
		Detail  string        `bson:"detail"`
	}
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}

	entries := make([]AuditEntry, len(docs))
	for i, d := range docs {
		entries[i] = AuditEntry{
			ID:      d.ID.Hex(),
			ActorID: d.ActorID,
			Action:  d.Action,
			Target:  d.Target,
			OK:      d.Result == auditOK,
			Detail:  d.Detail,
			At:      d.At,
		}
	}
	return entries, nil
}
