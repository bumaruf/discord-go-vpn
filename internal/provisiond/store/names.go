package store

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// The Mongo names, shared with the panel (panel/lib/mongo-names.ts).

const (
	invitesCollection    = "invites"
	devicesCollection    = "devices"
	samplesCollection    = "samples"
	sessionsCollection   = "sessions"
	dailyUsageCollection = "daily_usage"
	auditLogCollection   = "audit_log"

	accountsCollection        = "accounts"
	loginRequestsCollection   = "login_requests"
	accountSessionsCollection = "account_sessions"
	loginQRsCollection        = "login_qrs"
	roomsCollection           = "rooms"
	roomMembersCollection     = "room_members"
	roomEventsCollection      = "room_events"
	settingsCollection        = "settings"
)

const (
	fieldTokenHash      = "tokenHash"
	fieldStatus         = "status"
	fieldRevokedAt      = "revokedAt"
	fieldInviteID       = "inviteId"
	fieldDeviceID       = "deviceId"
	fieldName           = "name"
	fieldOSUser         = "osUser"
	fieldLabel          = "label"
	fieldFirstIP        = "firstIp"
	fieldLastIP         = "lastIp"
	fieldLastSeenAt     = "lastSeenAt"
	fieldBlockedAt      = "blockedAt"
	fieldCreatedAt      = "createdAt"
	fieldAccessCount    = "accessCount"
	fieldTimestamp      = "ts"
	fieldMeta           = "meta"
	fieldScope          = "scope"
	fieldIdentity       = "identity"
	fieldDownBps        = "downBps"
	fieldUpBps          = "upBps"
	fieldPublicKey      = "pubKey"
	fieldIP             = "ip"
	fieldOriginIP       = "originIp"
	fieldRxBytes        = "rxBytes"
	fieldTxBytes        = "txBytes"
	fieldUpdatedAt      = "updatedAt"
	fieldLastHandshake  = "lastHandshake"
	fieldStartedAt      = "startedAt"
	fieldDay            = "day"
	fieldOnlineSeconds  = "onlineSeconds"
	fieldKind           = "kind"
	fieldPrefix         = "prefix"
	fieldCreatedBy      = "createdBy"
	fieldMaxLeases      = "maxLeases"
	fieldActorID        = "actorId"
	fieldAction         = "action"
	fieldTarget         = "target"
	fieldAt             = "at"
	fieldResult         = "result"
	fieldDetail         = "detail"
	fieldEmail          = "email"
	fieldCode           = "code"
	fieldExpiresAt      = "expiresAt"
	fieldMaxSignups     = "maxSignups"
	fieldSignupCount    = "signupCount"
	fieldLinkHash       = "linkHash"
	fieldAttempts       = "attempts"
	fieldState          = "state"
	fieldAccountID      = "accountId"
	fieldIndex          = "index"
	fieldOwnerID        = "ownerId"
	fieldMaxMembers     = "maxMembers"
	fieldRoomID         = "roomId"
	fieldHost           = "host"
	fieldRole           = "role"
	fieldNickname       = "nickname"
	fieldRoomName       = "roomName"
	fieldActorNickname  = "actorNickname"
	fieldTargetID       = "targetId"
	fieldTargetNickname = "targetNickname"
)

// Stored values.
const (
	InviteActive  = "active"
	InviteRevoked = "revoked"

	// InviteIndividual is also the kind of invites stored before kinds existed.
	InviteIndividual = "individual"
	InviteGlobal     = "global"

	auditOK    = "ok"
	auditError = "error"

	sessionOnline  = "online"
	sessionOffline = "offline"

	scopeServer = "server"
	scopeUser   = "user"

	// unnamedDevice is the name of a device whose client sent no label.
	unnamedDevice = ""
)

// AuditActions are the actions the audit log stores; the panel sends one with each entry.
var AuditActions = []string{
	"create_invite",
	"revoke_invite",
	"reactivate_invite",
	"delete_invite",
	"set_invite_max_leases",
	"disconnect",
	"create_access_key",
	"suspend_account",
	"reactivate_account",
	"set_account_role",
	"delete_room",
	"save_settings",
	"block_device",
	"unblock_device",
}

// InviteRecord is the part of an invite document the authenticator reads. Its bson tags
// are field names too.
type InviteRecord struct {
	ID        bson.ObjectID `bson:"_id"`
	Status    string        `bson:"status"`
	ExpiresAt *time.Time    `bson:"expiresAt"`
	// MaxLeases is missing on invites without a cap, and on those created before caps existed.
	MaxLeases *int `bson:"maxLeases"`
}
