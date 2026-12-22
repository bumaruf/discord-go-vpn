import { App } from '../../src/App'
import type { Api, Board, Boards } from '../board'
import { rooms, signedIn } from '../samples'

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
      host_name: 'maximiliano-albuquerque.shade',
      server_host: 'servidor-da-galera.casa.exemplo.com.br',
      version: 'v2.0.0-rc.12',
    }),
  }),
  nickname: settings({}, (actor) => actor.fill('Apelido', 'Rafa Lima')),
  'nickname-taken': settings(
    { updateNickname: () => Promise.reject(new Error('o endereço lia.shade já é de outra pessoa na sala Sexta do Valheim; escolha outro apelido')) },
    async (actor) => {
      await actor.fill('Apelido', 'Lia')
      await new Promise((painted) => requestAnimationFrame(painted))
      await actor.click('Salvar')
    },
  ),
  'name-taken': settings({
    rooms: async () => rooms.slice(0, 1).map((r) => ({ ...r, members: r.members.map((m) => ({ ...m, name_taken: m.account_id === 'rafa' })) })),
  }),
  'nickname-empty': settings({}, (actor) => actor.fill('Apelido', '!!')),
  'signing-out': { render: () => <App />, api: { state: async () => ({ ...signedIn, signing_out: true }) } },
} satisfies Boards
