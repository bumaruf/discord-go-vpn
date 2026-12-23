package store

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/account"
	"github.com/bumaruf/discord-go-vpn/internal/roomname"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var _ account.Store = (*Mongo)(nil)

// claimTimeout bounds ClaimRoomNames, which provisiond waits for at its start.
const claimTimeout = 30 * time.Second

// accountCollation matches emails ignoring case, as the accounts' unique index the panel
// creates (panel/lib/indexes.ts). Emails are stored lowercase too; this guards older rows.
var accountCollation = &options.Collation{Locale: "en", Strength: 2}

type accountDoc struct {
	ID       bson.ObjectID `bson:"_id"`
	Email    string        `bson:"email"`
	Nickname string        `bson:"nickname"`
	// RoomName is the nickname's roomname.Label, which a unique index keeps to one account;
	// missing without a nickname.
	RoomName  string         `bson:"roomName,omitempty"`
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
	err = m.updateExisting(ctx, accountsCollection, bson.M{"_id": oid}, bson.M{"$set": bson.M{
		fieldNickname: nickname, fieldRoomName: roomname.Label(nickname),
	}})
	if mongo.IsDuplicateKeyError(err) {
		return account.ErrNicknameTaken
	}
	return err
}

func (m *Mongo) RoomNameHolder(ctx context.Context, roomName string) (string, error) {
	a, err := m.findAccount(ctx, bson.M{fieldRoomName: roomName})
	if a == nil || err != nil {
		return "", err
	}
	return a.ID, nil
}

// noNickname is what an account whose nickname was cleared shows as in its rooms, so the name there
// is its new holder's.
const noNickname = "Sem apelido"

var errNoRoomNameIndex = errors.New("no unique index on accounts.roomName: run the database setup")

// ClaimRoomNames gives the accounts from before room names were unique theirs, the oldest first.
// One whose name is taken loses its nickname, so the app asks for another; it returns how many.
// Without the index it does nothing: it would give two accounts one name, and then the index
// couldn't be created.
func (m *Mongo) ClaimRoomNames(ctx context.Context) (cleared int, err error) {
	ctx, cancel := context.WithTimeout(ctx, claimTimeout)
	defer cancel()
	indexes, err := m.db.Collection(accountsCollection).Indexes().ListSpecifications(ctx)
	if err != nil {
		return 0, err
	}
	if !slices.ContainsFunc(indexes, func(i mongo.IndexSpecification) bool {
		_, err := i.KeysDocument.LookupErr(fieldRoomName)
		return err == nil && i.Unique != nil && *i.Unique
	}) {
		return 0, errNoRoomNameIndex
	}
	cursor, err := m.db.Collection(accountsCollection).Find(ctx,
		bson.M{fieldRoomName: bson.M{"$exists": false}, fieldNickname: bson.M{"$gt": ""}},
		options.Find().SetSort(bson.D{{Key: fieldCreatedAt, Value: 1}}))
	if err != nil {
		return 0, err
	}
	var docs []accountDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return 0, err
	}
	for _, d := range docs {
		err := m.SetNickname(ctx, d.ID.Hex(), d.Nickname)
		if errors.Is(err, account.ErrNicknameTaken) {
			cleared++
			// The rooms first: once the account is cleared, a next start doesn't look at it.
			if err = m.RenameMember(ctx, d.ID.Hex(), noNickname); err == nil {
				err = m.updateExisting(ctx, accountsCollection, bson.M{"_id": d.ID}, bson.M{"$set": bson.M{fieldNickname: ""}})
			}
		}
		if err != nil {
			return cleared, err
		}
	}
	return cleared, nil
}

// openInvite matches an active invite that hasn't expired.
func openInvite(now time.Time) bson.M {
	return bson.M{
		fieldStatus: InviteActive,
		"$or": bson.A{
			bson.M{fieldExpiresAt: nil}, // missing too
			bson.M{fieldExpiresAt: bson.M{"$gt": now}},
		},
	}
}

// signupInviteDoc is the part of an invite, v1 or access key, a signup checks.
type signupInviteDoc struct {
	ID          bson.ObjectID `bson:"_id"`
	Label       string        `bson:"label"`
	Kind        string        `bson:"kind"`
	TokenHash   string        `bson:"tokenHash"`
	MaxLeases   *int          `bson:"maxLeases"`
	MaxSignups  *int          `bson:"maxSignups"`
	SignupCount int           `bson:"signupCount"`
}

// maxSignups is how many people the invite signs up, or nil for any number. A v1 invite gives
// through accounts no more than it gave as a token: one person when individual, and in a group
// as many as could be connected at once.
func (d signupInviteDoc) maxSignups() *int {
	switch {
	case d.TokenHash == "":
		return d.MaxSignups
	case d.Kind != InviteGlobal:
		one := 1
		return &one
	case d.MaxLeases != nil && *d.MaxLeases > 0:
		return d.MaxLeases
	}
	return nil
}

func (d signupInviteDoc) full() bool {
	limit := d.maxSignups()
	return limit != nil && d.SignupCount >= *limit
}

// findSignupInvite returns nil, nil unless an open invite with signups left matches.
func (m *Mongo) findSignupInvite(ctx context.Context, match bson.M, now time.Time) (*signupInviteDoc, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()

	filter := openInvite(now)
	maps.Copy(filter, match)
	var doc signupInviteDoc
	err := m.db.Collection(invitesCollection).FindOne(ctx, filter).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if doc.full() {
		return nil, nil
	}
	return &doc, nil
}

func (m *Mongo) signupInvite(ctx context.Context, match bson.M, now time.Time) (*account.SignupInvite, error) {
	doc, err := m.findSignupInvite(ctx, match, now)
	if doc == nil || err != nil {
		return nil, err
	}
	return &account.SignupInvite{ID: doc.ID.Hex(), Label: doc.Label}, nil
}

func (m *Mongo) FindSignupInvite(ctx context.Context, key string, now time.Time) (*account.SignupInvite, error) {
	return m.signupInvite(ctx, bson.M{fieldCode: key}, now)
}

func (m *Mongo) FindSignupInviteByID(ctx context.Context, id string, now time.Time) (*account.SignupInvite, error) {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil, nil
	}
	return m.signupInvite(ctx, bson.M{"_id": oid}, now)
}

// takeSignup counts one signup of the invite, or returns account.ErrInvalidInvite.
func (m *Mongo) takeSignup(ctx context.Context, inviteID bson.ObjectID, now time.Time) error {
	doc, err := m.findSignupInvite(ctx, bson.M{"_id": inviteID}, now)
	if err != nil {
		return err
	}
	if doc == nil {
		return account.ErrInvalidInvite
	}
	filter := openInvite(now)
	filter["_id"] = inviteID
	if limit := doc.maxSignups(); limit != nil {
		// Checked again in the write, so two signups at once can't take the last one. Not
		// "less than", which a v1 invite, without the count until its first signup, wouldn't match.
		filter[fieldSignupCount] = bson.M{"$not": bson.M{"$gte": *limit}}
	}
	res, err := m.db.Collection(invitesCollection).UpdateOne(ctx, filter, bson.M{"$inc": bson.M{fieldSignupCount: 1}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return account.ErrInvalidInvite
	}
	return nil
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
		if err := m.takeSignup(ctx, oid, n.CreatedAt); err != nil {
			return account.Account{}, err
		}
		inviteID = &oid
	}

	doc := accountDoc{
		ID:        bson.NewObjectID(),
		Email:     n.Email,
		Nickname:  n.Nickname,
		RoomName:  roomname.Label(n.Nickname),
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
			if a, findErr := m.FindAccountByEmail(ctx, n.Email); findErr != nil || a != nil {
				return account.Account{}, errors.Join(findErr, account.ErrEmailTaken)
			}
			return account.Account{}, account.ErrNicknameTaken
		}
		return account.Account{}, err
	}
	return *doc.account(), nil
}

type requestDoc struct {
	ID         string     `bson:"_id"`
	Email      string     `bson:"email"`
	Code       string     `bson:"code,omitempty"`
	DeviceName string     `bson:"deviceName"`
	PollHash   string     `bson:"pollHash"`
	LinkHash   string     `bson:"linkHash"`
	CodeHash   string     `bson:"codeHash,omitempty"`
	Attempts   int        `bson:"attempts,omitempty"`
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
		CodeHash:   r.CodeHash,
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
	return doc.request(), nil
}

func (d requestDoc) request() *account.Request {
	r := &account.Request{
		ID:         d.ID,
		Email:      d.Email,
		Code:       d.Code,
		DeviceName: d.DeviceName,
		PollHash:   d.PollHash,
		LinkHash:   d.LinkHash,
		CodeHash:   d.CodeHash,
		Attempts:   d.Attempts,
		State:      d.State,
		AccountID:  d.AccountID,
		CreatedAt:  d.CreatedAt,
		ExpiresAt:  d.ExpiresAt,
	}
	if d.Signup != nil {
		r.Signup = &account.Signup{InviteID: d.Signup.InviteID, Nickname: d.Signup.Nickname}
	}
	return r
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

func (m *Mongo) TakeCodeAttempt(ctx context.Context, id string, max int, now time.Time) (*account.Request, error) {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()

	var doc requestDoc
	err := m.db.Collection(loginRequestsCollection).FindOneAndUpdate(ctx,
		bson.M{"_id": id, fieldState: account.RequestPending, fieldExpiresAt: bson.M{"$gt": now}, fieldAttempts: bson.M{"$not": bson.M{"$gte": max}}},
		bson.M{"$inc": bson.M{fieldAttempts: 1}},
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return doc.request(), nil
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
