import { ROUTES } from '../routes'
import type { ListedDevice } from './listed-devices'

export interface DeviceActionTexts {
  block: string
  drops: string
  /** Cutting off everything the device reaches through, done on that page; null without either. */
  cutOff: { title: string; description: string; href: string; label: string } | null
}

/**
 * An account's device reaches through the account (Discord's tunnel and the rooms), a v1 one
 * through its invite. A device an account adopted keeps its invite id, so the account wins.
 */
export function deviceActionTexts(
  device: Pick<ListedDevice, 'accountId' | 'inviteId'>,
): DeviceActionTexts {
  if (device.accountId) {
    return {
      block:
        'Derruba o túnel do Discord e a conexão das salas deste dispositivo e recusa as próximas até você desbloquear. A conta e os outros dispositivos dela continuam funcionando.',
      drops: 'O túnel do Discord e a conexão das salas dele caem na hora',
      cutOff: {
        title: 'Suspender a conta',
        description:
          'Tira o acesso da conta inteira, em todos os dispositivos e nas salas. A suspensão é feita na página de contas.',
        href: ROUTES.accounts.href,
        label: 'Abrir contas',
      },
    }
  }
  return {
    block:
      'Derruba a conexão e recusa as próximas até você desbloquear.' +
      (device.inviteId ? ' O token e os outros dispositivos dele continuam funcionando.' : ''),
    drops: 'A conexão dele cai na hora',
    cutOff: device.inviteId
      ? {
          title: 'Revogar o token',
          description:
            'Tira o acesso de vez, de todos os dispositivos que entraram pelo mesmo token. A revogação é feita na aba Tokens.',
          href: ROUTES.v1.href,
          label: 'Abrir tokens',
        }
      : null,
  }
}
