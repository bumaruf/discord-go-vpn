import { ROUTES } from '../../routes'

export const DEVICE_ACTION_TEXTS = {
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
