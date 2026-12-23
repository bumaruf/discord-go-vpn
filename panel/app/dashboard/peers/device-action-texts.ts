import { ROUTES } from '../routes'
import type { ListedDevice } from './listed-devices'

export interface DeviceActionTexts {
  block: string
  drops: string
  /** Cutting off everything the device reaches through, done on that page; null without an account. */
  cutOff: { title: string; description: string; href: string; label: string } | null
}

export function deviceActionTexts(device: Pick<ListedDevice, 'accountId'>): DeviceActionTexts {
  if (!device.accountId) {
    return {
      block: 'Derruba a conexão e recusa as próximas até você desbloquear.',
      drops: 'A conexão dele cai na hora',
      cutOff: null,
    }
  }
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
