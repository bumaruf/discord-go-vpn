import { App } from '../../src/App'
import type { Api, Board, Boards } from '../board'
import { signedIn } from '../samples'

const settings = (api: Partial<Api> = {}, play?: Board['play']): Board => ({
  render: () => <App />,
  api: { reopenedScreen: async () => JSON.stringify({ name: 'settings' }), ...api },
  play,
})

const refuses = async () => {
  throw new Error('permissão negada')
}

export default {
  idle: settings(),
  'autostart-off': settings({ autostart: async () => false }),
  'autostart-refused': settings({ autostart: async () => false, setAutostart: refuses }, (actor) =>
    actor.click('Iniciar com o sistema'),
  ),
  'long-names': settings({
    state: async () => ({
      ...signedIn,
      account: { ...signedIn.account, nickname: 'Maximiliano Albuquerque', email: 'maximiliano.albuquerque@empresa.exemplo.com' },
      server_host: 'servidor-da-galera.casa.exemplo.com.br',
      version: 'v2.0.0-rc.12',
    }),
  }),
  'signing-out': { render: () => <App />, api: { state: async () => ({ ...signedIn, signing_out: true }) } },
} satisfies Boards
