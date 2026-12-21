import { App } from '../../src/App'
import type { Boards } from '../board'
import { discordOff, signedIn } from '../samples'

export default {
  on: { render: () => <App /> },
  off: { render: () => <App />, api: { state: async () => ({ ...signedIn, discord: discordOff }) } },
} satisfies Boards
