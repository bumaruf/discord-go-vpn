/** GET and PUT /admin/settings (testdata/contracts/admin-settings.json). */
export interface ServerSettings {
  room_creation: 'everyone' | 'admins'
  rooms_per_account: number
  default_max_members: number
  account_max_leases: number
}

/** The ranges provisiond's settings.Validate accepts. */
export const SETTINGS_LIMITS = {
  roomsPerAccount: { min: 1, max: 254 },
  defaultMaxMembers: { min: 2, max: 253 },
  accountMaxLeases: { min: 1, max: 50 },
} as const
