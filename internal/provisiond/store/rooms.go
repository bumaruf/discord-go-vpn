package store

import (
	"context"
	"errors"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/provisiond/rooms"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var _ rooms.Store = (*Mongo)(nil)

type roomDoc struct {
	ID         bson.ObjectID `bson:"_id"`
	Name       string        `bson:"name"`
	Code       string        `bson:"code"`
	OwnerID    string        `bson:"ownerId"`
	MaxMembers int           `bson:"maxMembers"`
	Index      int           `bson:"index"`
	CreatedAt  time.Time     `bson:"createdAt"`
}

func (d roomDoc) room() rooms.Room {
	return rooms.Room{ID: d.ID.Hex(), Name: d.Name, Code: d.Code, OwnerID: d.OwnerID, MaxMembers: d.MaxMembers, Index: d.Index, CreatedAt: d.CreatedAt}
}

type memberDoc struct {
	RoomID    string    `bson:"roomId"`
	AccountID string    `bson:"accountId"`
	Nickname  string    `bson:"nickname"`
	Host      int       `bson:"host"`
	JoinedAt  time.Time `bson:"joinedAt"`
}

func (m *Mongo) UsedIndexes(ctx context.Context) ([]int, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()
	cursor, err := m.db.Collection(roomsCollection).Find(ctx, bson.M{}, options.Find().SetProjection(bson.M{fieldIndex: 1}))
	if err != nil {
		return nil, err
	}
	var docs []struct {
		Index int `bson:"index"`
	}
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	used := make([]int, len(docs))
	for i, d := range docs {
		used[i] = d.Index
	}
	return used, nil
}

func (m *Mongo) InsertRoom(ctx context.Context, r rooms.Room) (rooms.Room, error) {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	doc := roomDoc{ID: bson.NewObjectID(), Name: r.Name, Code: r.Code, OwnerID: r.OwnerID, MaxMembers: r.MaxMembers, Index: r.Index, CreatedAt: r.CreatedAt}
	if _, err := m.db.Collection(roomsCollection).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return rooms.Room{}, rooms.ErrConflict
		}
		return rooms.Room{}, err
	}
	return doc.room(), nil
}

func (m *Mongo) findRoom(ctx context.Context, filter bson.M) (*rooms.Room, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()
	var doc roomDoc
	err := m.db.Collection(roomsCollection).FindOne(ctx, filter).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r := doc.room()
	return &r, nil
}

func (m *Mongo) FindRoom(ctx context.Context, id string) (*rooms.Room, error) {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil, nil
	}
	return m.findRoom(ctx, bson.M{"_id": oid})
}

func (m *Mongo) FindRoomByCode(ctx context.Context, code string) (*rooms.Room, error) {
	return m.findRoom(ctx, bson.M{fieldCode: code})
}

func (m *Mongo) UpdateRoom(ctx context.Context, r rooms.Room) error {
	oid, err := bson.ObjectIDFromHex(r.ID)
	if err != nil {
		return rooms.ErrNotFound
	}
	err = m.updateExisting(ctx, roomsCollection, bson.M{"_id": oid}, bson.M{"$set": bson.M{
		fieldName:       r.Name,
		fieldCode:       r.Code,
		fieldOwnerID:    r.OwnerID,
		fieldMaxMembers: r.MaxMembers,
	}})
	if mongo.IsDuplicateKeyError(err) {
		return rooms.ErrConflict
	}
	return err
}

func (m *Mongo) DeleteRoom(ctx context.Context, id string) error {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	// Members first: a room left without members is harmless, members without a room aren't.
	if _, err := m.db.Collection(roomMembersCollection).DeleteMany(ctx, bson.M{fieldRoomID: id}); err != nil {
		return err
	}
	if _, err = m.db.Collection(roomsCollection).DeleteOne(ctx, bson.M{"_id": oid}); err != nil {
		return err
	}
	_, err = m.db.Collection(roomEventsCollection).DeleteMany(ctx, bson.M{fieldRoomID: id})
	return err
}

func (m *Mongo) CountOwnedRooms(ctx context.Context, accountID string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()
	n, err := m.db.Collection(roomsCollection).CountDocuments(ctx, bson.M{fieldOwnerID: accountID})
	return int(n), err
}

func (m *Mongo) Members(ctx context.Context, roomIDs ...string) ([]rooms.Member, error) {
	if len(roomIDs) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()
	cursor, err := m.db.Collection(roomMembersCollection).Find(ctx, bson.M{fieldRoomID: bson.M{"$in": roomIDs}},
		options.Find().SetSort(bson.D{{Key: fieldRoomID, Value: 1}, {Key: fieldHost, Value: 1}}))
	if err != nil {
		return nil, err
	}
	var docs []memberDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]rooms.Member, len(docs))
	for i, d := range docs {
		out[i] = rooms.Member(d)
	}
	return out, nil
}

func (m *Mongo) InsertMember(ctx context.Context, mem rooms.Member) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	_, err := m.db.Collection(roomMembersCollection).InsertOne(ctx, memberDoc(mem))
	if mongo.IsDuplicateKeyError(err) {
		return rooms.ErrConflict
	}
	return err
}

func (m *Mongo) DeleteMember(ctx context.Context, roomID, accountID string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	res, err := m.db.Collection(roomMembersCollection).DeleteOne(ctx, bson.M{fieldRoomID: roomID, fieldAccountID: accountID})
	if err != nil {
		return false, err
	}
	return res.DeletedCount == 1, nil
}

func (m *Mongo) RenameMember(ctx context.Context, accountID, nickname string) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	for _, copied := range []struct{ collection, id, nickname string }{
		{roomMembersCollection, fieldAccountID, fieldNickname},
		{roomEventsCollection, fieldActorID, fieldActorNickname},
		{roomEventsCollection, fieldTargetID, fieldTargetNickname},
	} {
		if _, err := m.db.Collection(copied.collection).UpdateMany(ctx, bson.M{copied.id: accountID}, bson.M{"$set": bson.M{copied.nickname: nickname}}); err != nil {
			return err
		}
	}
	return nil
}

func (m *Mongo) HostsOf(ctx context.Context, accountID string) (map[string]int, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()
	cursor, err := m.db.Collection(roomMembersCollection).Find(ctx, bson.M{fieldAccountID: accountID},
		options.Find().SetProjection(bson.M{fieldRoomID: 1, fieldHost: 1}))
	if err != nil {
		return nil, err
	}
	var docs []memberDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	hosts := make(map[string]int, len(docs))
	for _, d := range docs {
		hosts[d.RoomID] = d.Host
	}
	return hosts, nil
}

func (m *Mongo) RoomsOf(ctx context.Context, accountID string) ([]rooms.Room, error) {
	hosts, err := m.HostsOf(ctx, accountID)
	if err != nil {
		return nil, err
	}
	ids := make([]bson.ObjectID, 0, len(hosts))
	for id := range hosts {
		if oid, err := bson.ObjectIDFromHex(id); err == nil {
			ids = append(ids, oid)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()
	cursor, err := m.db.Collection(roomsCollection).Find(ctx, bson.M{"_id": bson.M{"$in": ids}}, options.Find().SetSort(bson.D{{Key: fieldIndex, Value: 1}}))
	if err != nil {
		return nil, err
	}
	var docs []roomDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]rooms.Room, len(docs))
	for i, d := range docs {
		out[i] = d.room()
	}
	return out, nil
}

type roomEventDoc struct {
	ID             bson.ObjectID `bson:"_id,omitempty"`
	RoomID         string        `bson:"roomId"`
	Kind           string        `bson:"kind"`
	ActorID        string        `bson:"actorId"`
	ActorNickname  string        `bson:"actorNickname"`
	TargetID       string        `bson:"targetId,omitempty"`
	TargetNickname string        `bson:"targetNickname,omitempty"`
	Detail         string        `bson:"detail,omitempty"`
	At             time.Time     `bson:"at"`
}

func (m *Mongo) AddEvent(ctx context.Context, e rooms.Event) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	_, err := m.db.Collection(roomEventsCollection).InsertOne(ctx, roomEventDoc{
		RoomID: e.RoomID, Kind: string(e.Kind), ActorID: e.ActorID, ActorNickname: e.ActorNickname,
		TargetID: e.TargetID, TargetNickname: e.TargetNickname, Detail: e.Detail, At: e.At,
	})
	return err
}

func (m *Mongo) RecentEvents(ctx context.Context, roomIDs []string, limit int) ([]rooms.Event, error) {
	ctx, cancel := context.WithTimeout(ctx, clientRequestTimeout)
	defer cancel()
	cursor, err := m.db.Collection(roomEventsCollection).Find(ctx,
		bson.M{fieldRoomID: bson.M{"$in": roomIDs}},
		options.Find().SetSort(bson.D{{Key: fieldAt, Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	var docs []roomEventDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]rooms.Event, len(docs))
	for i, d := range docs {
		out[i] = rooms.Event{
			ID: d.ID.Hex(), RoomID: d.RoomID, Kind: rooms.EventKind(d.Kind),
			ActorID: d.ActorID, ActorNickname: d.ActorNickname,
			TargetID: d.TargetID, TargetNickname: d.TargetNickname, Detail: d.Detail, At: d.At,
		}
	}
	return out, nil
}

func (m *Mongo) AllRooms(ctx context.Context) ([]rooms.Room, error) {
	ctx, cancel := context.WithTimeout(ctx, panelReadTimeout)
	defer cancel()
	cursor, err := m.db.Collection(roomsCollection).Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: fieldIndex, Value: 1}}))
	if err != nil {
		return nil, err
	}
	var docs []roomDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]rooms.Room, len(docs))
	for i, d := range docs {
		out[i] = d.room()
	}
	return out, nil
}
