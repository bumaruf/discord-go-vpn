package store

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
	fieldStatus         = "status"
	fieldRevokedAt      = "revokedAt"
	fieldDeviceID       = "deviceId"
	fieldName           = "name"
	fieldOSUser         = "osUser"
	fieldAppVersion     = "appVersion"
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
	fieldCreatedBy      = "createdBy"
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
	"revoke_invite",
	"reactivate_invite",
	"delete_invite",
	"create_access_key",
	"suspend_account",
	"reactivate_account",
	"set_account_role",
	"delete_room",
	"save_settings",
	"block_device",
	"unblock_device",
}
