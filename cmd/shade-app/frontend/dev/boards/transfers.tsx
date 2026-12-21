import { App } from '../../src/App'
import type { Boards } from '../board'

export default {
  idle: { render: () => <App />, api: { reopenedScreen: async () => JSON.stringify({ name: 'transfers' }) } },
} satisfies Boards
