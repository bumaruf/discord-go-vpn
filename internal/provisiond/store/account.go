package store

import (
	"context"
	"errors"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var _ account.Store = (*Mongo)(nil)

// accountCollation matches emails ignoring case, as the accounts' unique index the panel
// creates (panel/lib/indexes.ts). Emails are stored lowercase too; this guards older rows.
var accountCollation = &options.Collation{Locale: "en", Strength: 2}

type accountDoc struct {
	ID        bson.ObjectID  `bson:"_id"`
	Email     string         `bson:"email"`
	Nickname  string         `bson:"nickname"`
	Role      string         `bson:"role"`
	Status    string         `bson:"status"`
	InviteID  *bson.ObjectID `bson:"inviteId"`
	CreatedAt time.Time      `bson:"createdAt"`
}

func (d accountDoc) account() *account.Account {
	a := &account.Account{
		ID:        d.ID.Hex(),
		Email:     d.Email,
		Nickname:  d.Nickname,
		Role:      d.Role,
		Status:    d.Status,
		CreatedAt: d.CreatedAt,
	}
	if d.InviteID != nil {
		a.InviteID = d.InviteID.Hex()
	}
	return a
}

func (m *Mongo) findAccount(ctx context.Context, filter bson.M) (*account.Account, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()

	var doc accountDoc
	err := m.db.Collection(accountsCollection).FindOne(ctx, filter, options.FindOne().SetCollation(accountCollation)).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return doc.account(), nil
}

func (m *Mongo) FindAccountByEmail(ctx context.Context, email string) (*account.Account, error) {
	return m.findAccount(ctx, bson.M{fieldEmail: email})
}

func (m *Mongo) FindAccount(ctx context.Context, id string) (*account.Account, error) {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil, nil
	}
	return m.findAccount(ctx, bson.M{"_id": oid})
}

func (m *Mongo) SetNickname(ctx context.Context, accountID, nickname string) error {
	oid, err := bson.ObjectIDFromHex(accountID)
	if err != nil {
		return err
	}
	return m.updateExisting(ctx, accountsCollection, bson.M{"_id": oid}, bson.M{"$set": bson.M{fieldNickname: nickname}})
}

// signupAvailable matches an active invite with this code that hasn't expired and has
// signups left. An invite without maxSignups takes any number.
func signupAvailable(now time.Time) bson.M {
	return bson.M{
		fieldStatus: InviteActive,
		"$and": bson.A{
			bson.M{"$or": bson.A{
				bson.M{fieldExpiresAt: bson.M{"$exists": false}},
				bson.M{fieldExpiresAt: nil},
				bson.M{fieldExpiresAt: bson.M{"$gt": now}},
			}},
			bson.M{"$or": bson.A{
				bson.M{fieldMaxSignups: bson.M{"$exists": false}},
				bson.M{fieldMaxSignups: nil},
				bson.M{"$expr": bson.M{"$lt": bson.A{bson.M{"$ifNull": bson.A{"$" + fieldSignupCount, 0}}, "$" + fieldMaxSignups}}},
			}},
		},
	}
}

func (m *Mongo) FindSignupInvite(ctx context.Context, code string, now time.Time) (*account.SignupInvite, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()

	filter := signupAvailable(now)
	filter[fieldCode] = code
	var doc struct {
		ID    bson.ObjectID `bson:"_id"`
		Label string        `bson:"label"`
	}
	err := m.db.Collection(invitesCollection).FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{"_id": 1, fieldLabel: 1})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &account.SignupInvite{ID: doc.ID.Hex(), Label: doc.Label}, nil
}

func (m *Mongo) CreateAccount(ctx context.Context, n account.NewAccount) (account.Account, error) {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	var inviteID *bson.ObjectID
	if n.InviteID != "" {
		oid, err := bson.ObjectIDFromHex(n.InviteID)
		if err != nil {
			return account.Account{}, account.ErrInvalidInvite
		}
		filter := signupAvailable(n.CreatedAt)
		filter["_id"] = oid
		res, err := m.db.Collection(invitesCollection).UpdateOne(ctx, filter, bson.M{"$inc": bson.M{fieldSignupCount: 1}})
		if err != nil {
			return account.Account{}, err
		}
		if res.MatchedCount == 0 {
			return account.Account{}, account.ErrInvalidInvite
		}
		inviteID = &oid
	}

	doc := accountDoc{
		ID:        bson.NewObjectID(),
		Email:     n.Email,
		Nickname:  n.Nickname,
		Role:      n.Role,
		Status:    account.StatusActive,
		InviteID:  inviteID,
		CreatedAt: n.CreatedAt,
	}
	if _, err := m.db.Collection(accountsCollection).InsertOne(ctx, doc); err != nil {
		if inviteID != nil {
			// Gives the signup back: this account was never created.
			_, _ = m.db.Collection(invitesCollection).UpdateOne(ctx, bson.M{"_id": *inviteID}, bson.M{"$inc": bson.M{fieldSignupCount: -1}})
		}
		if mongo.IsDuplicateKeyError(err) {
			return account.Account{}, account.ErrEmailTaken
		}
		return account.Account{}, err
	}
	return *doc.account(), nil
}

type requestDoc struct {
	ID         string     `bson:"_id"`
	Email      string     `bson:"email"`
	Code       string     `bson:"code"`
	DeviceName string     `bson:"deviceName"`
	PollHash   string     `bson:"pollHash"`
	LinkHash   string     `bson:"linkHash"`
	Signup     *signupDoc `bson:"signup,omitempty"`
	State      string     `bson:"state"`
	AccountID  string     `bson:"accountId,omitempty"`
	CreatedAt  time.Time  `bson:"createdAt"`
	ExpiresAt  time.Time  `bson:"expiresAt"`
}

type signupDoc struct {
	InviteID string `bson:"inviteId,omitempty"`
	Nickname string `bson:"nickname"`
}

func (m *Mongo) InsertRequest(ctx context.Context, r account.Request) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	doc := requestDoc{
		ID:         r.ID,
		Email:      r.Email,
		Code:       r.Code,
		DeviceName: r.DeviceName,
		PollHash:   r.PollHash,
		LinkHash:   r.LinkHash,
		State:      r.State,
		AccountID:  r.AccountID,
		CreatedAt:  r.CreatedAt,
		ExpiresAt:  r.ExpiresAt,
	}
	if r.Signup != nil {
		doc.Signup = &signupDoc{InviteID: r.Signup.InviteID, Nickname: r.Signup.Nickname}
	}
	_, err := m.db.Collection(loginRequestsCollection).InsertOne(ctx, doc)
	return err
}

func (m *Mongo) findRequest(ctx context.Context, filter bson.M) (*account.Request, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()

	var doc requestDoc
	err := m.db.Collection(loginRequestsCollection).FindOne(ctx, filter).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r := &account.Request{
		ID:         doc.ID,
		Email:      doc.Email,
		Code:       doc.Code,
		DeviceName: doc.DeviceName,
		PollHash:   doc.PollHash,
		LinkHash:   doc.LinkHash,
		State:      doc.State,
		AccountID:  doc.AccountID,
		CreatedAt:  doc.CreatedAt,
		ExpiresAt:  doc.ExpiresAt,
	}
	if doc.Signup != nil {
		r.Signup = &account.Signup{InviteID: doc.Signup.InviteID, Nickname: doc.Signup.Nickname}
	}
	return r, nil
}

func (m *Mongo) FindRequest(ctx context.Context, id string) (*account.Request, error) {
	return m.findRequest(ctx, bson.M{"_id": id})
}

func (m *Mongo) FindRequestByLink(ctx context.Context, linkHash string) (*account.Request, error) {
	return m.findRequest(ctx, bson.M{fieldLinkHash: linkHash})
}

func (m *Mongo) SetRequestState(ctx context.Context, id, from, to, accountID string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	set := bson.M{fieldState: to}
	if accountID != "" {
		set[fieldAccountID] = accountID
	}
	res, err := m.db.Collection(loginRequestsCollection).UpdateOne(ctx, bson.M{"_id": id, fieldState: from}, bson.M{"$set": set})
	if err != nil {
		return false, err
	}
	return res.MatchedCount == 1, nil
}

type sessionDoc struct {
	TokenHash  string     `bson:"_id"`
	AccountID  string     `bson:"accountId"`
	DeviceName string     `bson:"deviceName"`
	CreatedAt  time.Time  `bson:"createdAt"`
	RevokedAt  *time.Time `bson:"revokedAt,omitempty"`
}

func (m *Mongo) InsertSession(ctx context.Context, s account.Session) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	_, err := m.db.Collection(accountSessionsCollection).InsertOne(ctx, sessionDoc{
		TokenHash:  s.TokenHash,
		AccountID:  s.AccountID,
		DeviceName: s.DeviceName,
		CreatedAt:  s.CreatedAt,
	})
	return err
}

func (m *Mongo) FindSession(ctx context.Context, tokenHash string) (*account.Session, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()

	var doc sessionDoc
	err := m.db.Collection(accountSessionsCollection).FindOne(ctx, bson.M{"_id": tokenHash, fieldRevokedAt: bson.M{"$exists": false}}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &account.Session{TokenHash: doc.TokenHash, AccountID: doc.AccountID, DeviceName: doc.DeviceName, CreatedAt: doc.CreatedAt}, nil
}

func (m *Mongo) RevokeSession(ctx context.Context, tokenHash string, at time.Time) error {
	return m.updateExisting(ctx, accountSessionsCollection, bson.M{"_id": tokenHash}, bson.M{"$set": bson.M{fieldRevokedAt: at}})
}

// loginQRDoc is keyed by the code's hash, like a session by its token's.
type loginQRDoc struct {
	CodeHash  string    `bson:"_id"`
	AccountID string    `bson:"accountId"`
	CreatedAt time.Time `bson:"createdAt"`
	ExpiresAt time.Time `bson:"expiresAt"`
}

func (m *Mongo) InsertLoginQR(ctx context.Context, q account.LoginQR) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	_, err := m.db.Collection(loginQRsCollection).InsertOne(ctx, loginQRDoc(q))
	return err
}

func (m *Mongo) TakeLoginQR(ctx context.Context, codeHash string, now time.Time) (*account.LoginQR, error) {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	var doc loginQRDoc
	err := m.db.Collection(loginQRsCollection).FindOneAndDelete(ctx, bson.M{"_id": codeHash, fieldExpiresAt: bson.M{"$gt": now}}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	q := account.LoginQR(doc)
	return &q, nil
}
