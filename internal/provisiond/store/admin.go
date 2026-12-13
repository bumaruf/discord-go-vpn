package store

import (
	"context"
	"errors"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/provisiond/settings"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var (
	_ AdminData      = (*Mongo)(nil)
	_ settings.Store = (*Mongo)(nil)
)

// ErrDuplicate means a unique field, such as an invite code, is taken.
var ErrDuplicate = errors.New("duplicate")

// AdminData is what the panel's v2 pages read and write: signup links, accounts, settings.
type AdminData interface {
	// InsertSignupLink returns ErrDuplicate when the code is taken.
	InsertSignupLink(ctx context.Context, link NewSignupLink) error
	// ListAccounts returns the newest accounts first.
	ListAccounts(ctx context.Context, limit int) ([]account.Account, error)
	CountAccounts(ctx context.Context) (int, error)
	// SetAccountStatus and SetAccountRole return false when no account has the id.
	SetAccountStatus(ctx context.Context, accountID, status string) (bool, error)
	SetAccountRole(ctx context.Context, accountID, role string) (bool, error)
	settings.Store
}

// NewSignupLink is an invite people sign up with, by its code.
type NewSignupLink struct {
	Label      string
	Kind       string
	Code       string
	MaxSignups *int
	ExpiresAt  *time.Time
	CreatedBy  string
	CreatedAt  time.Time
}

func (m *Mongo) InsertSignupLink(ctx context.Context, link NewSignupLink) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	doc := bson.M{
		fieldLabel:       link.Label,
		fieldKind:        link.Kind,
		fieldCode:        link.Code,
		fieldStatus:      InviteActive,
		fieldSignupCount: 0,
		fieldCreatedBy:   link.CreatedBy,
		fieldCreatedAt:   link.CreatedAt,
	}
	if link.MaxSignups != nil {
		doc[fieldMaxSignups] = *link.MaxSignups
	}
	if link.ExpiresAt != nil {
		doc[fieldExpiresAt] = *link.ExpiresAt
	}
	_, err := m.db.Collection(invitesCollection).InsertOne(ctx, doc)
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicate
	}
	return err
}

func (m *Mongo) ListAccounts(ctx context.Context, limit int) ([]account.Account, error) {
	ctx, cancel := context.WithTimeout(ctx, panelReadTimeout)
	defer cancel()
	cursor, err := m.db.Collection(accountsCollection).Find(ctx, bson.M{},
		options.Find().SetSort(bson.D{{Key: fieldCreatedAt, Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	var docs []accountDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]account.Account, len(docs))
	for i, d := range docs {
		out[i] = *d.account()
	}
	return out, nil
}

func (m *Mongo) CountAccounts(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, panelReadTimeout)
	defer cancel()
	n, err := m.db.Collection(accountsCollection).CountDocuments(ctx, bson.M{})
	return int(n), err
}

func (m *Mongo) SetAccountStatus(ctx context.Context, accountID, status string) (bool, error) {
	return m.setAccountField(ctx, accountID, fieldStatus, status)
}

func (m *Mongo) SetAccountRole(ctx context.Context, accountID, role string) (bool, error) {
	return m.setAccountField(ctx, accountID, fieldRole, role)
}

func (m *Mongo) setAccountField(ctx context.Context, accountID, field, value string) (bool, error) {
	oid, err := bson.ObjectIDFromHex(accountID)
	if err != nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	res, err := m.db.Collection(accountsCollection).UpdateByID(ctx, oid, bson.M{"$set": bson.M{field: value}})
	if err != nil {
		return false, err
	}
	return res.MatchedCount == 1, nil
}

// settingsID is the one settings document.
const settingsID = "global"

type settingsDoc struct {
	RoomCreation      string `bson:"roomCreation"`
	RoomsPerAccount   int    `bson:"roomsPerAccount"`
	DefaultMaxMembers int    `bson:"defaultMaxMembers"`
	AccountMaxLeases  int    `bson:"accountMaxLeases"`
}

func (m *Mongo) Settings(ctx context.Context) (*settings.Settings, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()
	var doc settingsDoc
	err := m.db.Collection(settingsCollection).FindOne(ctx, bson.M{"_id": settingsID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := settings.Settings(doc)
	return &s, nil
}

func (m *Mongo) SaveSettings(ctx context.Context, s settings.Settings) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	_, err := m.db.Collection(settingsCollection).ReplaceOne(ctx, bson.M{"_id": settingsID}, settingsDoc(s), options.Replace().SetUpsert(true))
	return err
}
