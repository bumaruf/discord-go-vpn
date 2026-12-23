// The Mongo names the Node scripts and the invite and audit wire values use. provisiond's
// internal/provisiond/store/names.go holds the full set, and every name here must match it.

const STORED_NAMES = {
  collection: {
    invites: 'invites',
    devices: 'devices',
    samples: 'samples',
    dailyUsage: 'daily_usage',
    auditLog: 'audit_log',
    accounts: 'accounts',
    loginRequests: 'login_requests',
    accountSessions: 'account_sessions',
    loginQrs: 'login_qrs',
    rooms: 'rooms',
    roomMembers: 'room_members',
    roomEvents: 'room_events',
  },
  field: {
    status: 'status',
    createdAt: 'createdAt',
    inviteId: 'inviteId',
    name: 'name',
    osUser: 'osUser',
    lastSeenAt: 'lastSeenAt',
    timestamp: 'ts',
    meta: 'meta',
    identity: 'identity',
    day: 'day',
    at: 'at',
    email: 'email',
    roomName: 'roomName',
    code: 'code',
    expiresAt: 'expiresAt',
    accountId: 'accountId',
    index: 'index',
    roomId: 'roomId',
    host: 'host',
  },
  inviteStatus: { active: 'active', revoked: 'revoked' },
  inviteKind: { individual: 'individual', global: 'global' },
  auditAction: {
    revokeInvite: 'revoke_invite',
    reactivateInvite: 'reactivate_invite',
    deleteInvite: 'delete_invite',
    createAccessKey: 'create_access_key',
    suspendAccount: 'suspend_account',
    reactivateAccount: 'reactivate_account',
    setAccountRole: 'set_account_role',
    deleteRoom: 'delete_room',
    saveSettings: 'save_settings',
    blockDevice: 'block_device',
    unblockDevice: 'unblock_device',
  },
} as const

export const COLLECTION = STORED_NAMES.collection

export const FIELD = STORED_NAMES.field

// Stored values.

export const INVITE_STATUS = STORED_NAMES.inviteStatus

/** Organizational only: provisiond treats both kinds alike. */
export const INVITE_KIND = STORED_NAMES.inviteKind

export const AUDIT_ACTION = STORED_NAMES.auditAction

export type ValueOf<T> = T[keyof T]
