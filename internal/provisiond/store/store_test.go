package store

import (
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSessionUpsert(t *testing.T) {
	accountOID, err := bson.ObjectIDFromHex(deviceTestAccount)
	if err != nil {
		t.Fatal(err)
	}
	started := deviceTestTime.Add(-time.Hour)
	handshake := deviceTestTime.Add(-10 * time.Second)

	session := Session{
		LeaseID:   "lease",
		AccountID: deviceTestAccount,
		DeviceID:  "65f1a2b3c4d5e6f7a8b9c0d2",
		Label:     "laptop",
		PublicKey: "key",
		IP:        "10.9.0.10",
		Origin:    "198.51.x.x",
		RxBytes:   100,
		TxBytes:   200,
		UpdatedAt: deviceTestTime,
		StartedAt: started,
	}
	doc := func(status string) bson.M {
		return bson.M{
			fieldAccountID: accountOID,
			fieldDeviceID:  "65f1a2b3c4d5e6f7a8b9c0d2",
			fieldLabel:     "laptop",
			fieldPublicKey: "key",
			fieldIP:        "10.9.0.10",
			fieldOriginIP:  "198.51.x.x",
			fieldRxBytes:   uint64(100),
			fieldTxBytes:   uint64(200),
			fieldStatus:    status,
			fieldUpdatedAt: deviceTestTime,
		}
	}

	online := session
	online.Online = true
	online.LastHandshake = handshake
	onlineDoc := doc(sessionOnline)
	onlineDoc[fieldLastHandshake] = handshake

	cases := []struct {
		name    string
		session Session
		want    bson.M
	}{
		{"online, with a handshake", online, onlineDoc},
		{"offline, without a handshake", session, doc(sessionOffline)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			filter, update := sessionUpsert(c.session)
			if want := (bson.M{"_id": "lease"}); !reflect.DeepEqual(filter, want) {
				t.Errorf("filter = %v, want %v", filter, want)
			}
			want := bson.M{"$set": c.want, "$setOnInsert": bson.M{fieldStartedAt: started}}
			if !reflect.DeepEqual(update, want) {
				t.Errorf("update:\n got %v\nwant %v", update, want)
			}
		})
	}
}
