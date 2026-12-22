import { App } from '../../src/App'
import type { Api, Board, Boards } from '../board'
import { me, nameless, signedIn, signedOut } from '../samples'

const linux = (api: Partial<Api> = {}, play?: Board['play']): Board => ({ render: () => <App />, api, play })
const windows = (api: Partial<Api> = {}, play?: Board['play']): Board =>
  linux({ frameless: async () => true, ...api }, play)

const account = `Conta de ${me.nickname}: celular, configurações e sair`

/** The bar and the screens without it, where Windows leaves the window's buttons to the page. */
export default {
  windows: windows(),
  'windows-menu': windows({}, (actor) => actor.click(account)),
  'windows-dialog': windows({ reopenedScreen: async () => JSON.stringify({ name: 'new', mode: 'create' }) }),
  'windows-signin': windows({ state: async () => signedOut }),
  'windows-nickname': windows({ state: async () => nameless }),
  'windows-wait': windows({ state: async () => ({ ...signedIn, signing_out: true }) }),
  'windows-loading': windows({ state: () => new Promise(() => {}) }),
  linux: linux(),
  'linux-signin': linux({ state: async () => signedOut }),
} satisfies Boards
