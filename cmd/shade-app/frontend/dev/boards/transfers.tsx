import type { Transfer } from '../../src/api'
import { App } from '../../src/App'
import type { Boards } from '../board'

const MB = 1024 * 1024
const underway: Transfer[] = [
  { id: 't1', role: 'receiver', stage: 'connecting', peer: 'Lia', files: 3, bytes: 12 * MB },
  {
    id: 't2', role: 'sender', stage: 'moving', peer: 'Caio', files: 24, bytes: 80 * MB,
    progress: { path: 'fotos/praia.jpg', file: 9, files: 24, done: 31 * MB, total: 80 * MB },
  },
]
const screen = { reopenedScreen: async () => JSON.stringify({ name: 'transfers' }) }

export default {
  idle: { render: () => <App />, api: screen },
  underway: { render: () => <App />, api: { ...screen, transfers: async () => underway } },
} satisfies Boards
