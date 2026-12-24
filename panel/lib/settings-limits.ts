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

/** How many rooms fit in the server's network: MaxRooms in internal/provisiond/rooms. */
export const MAX_ROOMS = 254

export type NumberSetting = keyof typeof SETTINGS_LIMITS

export const ROOM_CREATION_LABEL: Record<ServerSettings['room_creation'], string> = {
  everyone: 'Qualquer conta',
  admins: 'Só administradores',
}

export const NUMBER_LABEL: Record<NumberSetting, string> = {
  roomsPerAccount: 'Salas por conta',
  defaultMaxMembers: 'Pessoas por sala',
  accountMaxLeases: 'Dispositivos por conta',
}
