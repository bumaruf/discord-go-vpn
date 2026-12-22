import { ROUTES, V1_ROUTES } from '../routes'
import type { DeviceScope } from './device-scope'

interface ScopeTexts {
  href: string
  /** What a device of the list belongs to. */
  owner: string
  search: string
  group: string
  grouped: string
  empty: string
}

export const SCOPE_TEXTS: Record<DeviceScope, ScopeTexts> = {
  accounts: {
    href: ROUTES.peers.href,
    owner: 'Conta',
    search: 'Buscar dispositivo, usuário, IP ou conta…',
    group: 'Agrupar por conta',
    grouped: 'Agrupado por conta',
    empty:
      'Cada dispositivo aparece nesta lista a partir da primeira vez que se conecta com uma conta, e continua nela depois de desconectar.',
  },
  invites: {
    href: V1_ROUTES.devices.href,
    owner: 'Token',
    search: 'Buscar dispositivo, usuário, IP ou token…',
    group: 'Agrupar por token',
    grouped: 'Agrupado por token',
    empty:
      'Quem se conecta com um token aparece aqui. Quando a pessoa cria uma conta, o dispositivo passa para “Quem está usando”, com o histórico.',
  },
}
