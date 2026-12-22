export const ROUTES = {
  overview: { href: '/dashboard', title: 'Visão geral' },
  peers: { href: '/dashboard/peers', title: 'Quem está usando' },
  invites: { href: '/dashboard/invites', title: 'Convites' },
  accounts: { href: '/dashboard/accounts', title: 'Contas' },
  rooms: { href: '/dashboard/rooms', title: 'Salas' },
  settings: { href: '/dashboard/settings', title: 'Configurações' },
  v1: { href: '/dashboard/v1', title: 'Versão 1' },
} as const

export type PanelRoute = (typeof ROUTES)[keyof typeof ROUTES]

/** The v1 area, `ROUTES.v1`, is left out: the navigation sets it apart, and only while v1 is in use. */
export const PANEL_ROUTES: PanelRoute[] = [
  ROUTES.overview,
  ROUTES.peers,
  ROUTES.invites,
  ROUTES.accounts,
  ROUTES.rooms,
  ROUTES.settings,
]

export const V1_ROUTES = {
  invites: { href: ROUTES.v1.href, title: 'Tokens' },
  devices: { href: `${ROUTES.v1.href}/devices`, title: 'Dispositivos' },
} as const

// The overview's path prefixes every other page, so it is active only on an exact match.
export function isRouteActive(href: string, pathname: string): boolean {
  return href === ROUTES.overview.href ? pathname === href : pathname.startsWith(href)
}
