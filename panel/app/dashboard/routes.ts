export const ROUTES = {
  overview: { href: '/dashboard', title: 'Visão geral' },
  accounts: { href: '/dashboard/accounts', title: 'Contas' },
  rooms: { href: '/dashboard/rooms', title: 'Salas' },
  invites: { href: '/dashboard/invites', title: 'Convites' },
  audit: { href: '/dashboard/audit', title: 'Auditoria' },
  settings: { href: '/dashboard/settings', title: 'Configurações' },
} as const

export type PanelRoute = (typeof ROUTES)[keyof typeof ROUTES]

/** The others open from the account menu. */
export const PANEL_TABS: PanelRoute[] = [
  ROUTES.overview,
  ROUTES.accounts,
  ROUTES.rooms,
  ROUTES.invites,
]

/** The query string keys that open something over a page, so it can be linked. */
export const DEVICE_PARAM = 'device'
export const KEY_PARAM = 'key'
export const ROOM_PARAM = 'room'
export const NEW_KEY_PARAM = 'new'

export const NEW_KEY_HREF = `${ROUTES.invites.href}?${NEW_KEY_PARAM}=1`

export function accountHref(accountId: string, deviceId?: string): string {
  const path = `${ROUTES.accounts.href}/${encodeURIComponent(accountId)}`
  return deviceId ? `${path}?${DEVICE_PARAM}=${encodeURIComponent(deviceId)}` : path
}

export function keyHref(inviteId: string): string {
  return `${ROUTES.invites.href}?${KEY_PARAM}=${encodeURIComponent(inviteId)}`
}

export function roomHref(roomId: string): string {
  return `${ROUTES.rooms.href}?${ROOM_PARAM}=${encodeURIComponent(roomId)}`
}

// The overview's path prefixes every other page, so it is active only on an exact match.
export function isRouteActive(href: string, pathname: string): boolean {
  return href === ROUTES.overview.href ? pathname === href : pathname.startsWith(href)
}
