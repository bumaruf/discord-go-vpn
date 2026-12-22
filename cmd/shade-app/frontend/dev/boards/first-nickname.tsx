import { App } from '../../src/App'
import type { Api, Board, Boards } from '../board'
import { nameless } from '../samples'

const board = (api: Partial<Api> = {}, play?: Board['play']): Board => ({
  render: () => <App />,
  api: { state: async () => nameless, ...api },
  play,
})
const at = (screen: object): Partial<Api> => ({ reopenedScreen: async () => JSON.stringify(screen) })
const refuse = (reason: string): Partial<Api> => ({ updateNickname: () => Promise.reject(new Error(reason)) })
const save: Board['play'] = async (actor) => {
  await actor.fill('Apelido', 'Rafa Lima')
  await new Promise((painted) => requestAnimationFrame(painted))
  await actor.click('Continuar')
}

export default {
  idle: board(),
  typed: board({}, (actor) => actor.fill('Apelido', 'Rafa Lima')),
  empty: board({}, (actor) => actor.click('Continuar')),
  taken: board(refuse('o endereço rafa-lima.shade já é de outra pessoa na sala Sexta do Valheim; escolha outro apelido'), save),
  offline: board(refuse('não consegui falar com o servidor; confira a sua internet'), save),
  saving: board({ updateNickname: () => new Promise(() => {}) }, save),
  'before-room': board(at({ name: 'new', mode: 'create' }), async (actor) => {
    await actor.click('Agora não')
    await actor.fill('Apelido', 'Rafa Lima')
  }),
  menu: board({}, async (actor) => {
    await actor.click('Agora não')
    await actor.click('Conta de rafa@exemplo.com: celular, configurações e sair')
  }),
  settings: board(at({ name: 'settings' }), (actor) => actor.click('Agora não')),
} satisfies Boards
