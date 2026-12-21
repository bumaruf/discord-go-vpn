import { App } from '../../src/App'
import type { Boards } from '../board'
import { rooms } from '../samples'

const at = (screen: object) => ({ reopenedScreen: async () => JSON.stringify(screen) })

export default {
  list: { render: () => <App />, api: at({ name: 'rooms' }) },
  empty: { render: () => <App />, api: { ...at({ name: 'rooms' }), rooms: async () => [] } },
  room: { render: () => <App />, api: at({ name: 'room', id: rooms[0].id }) },
} satisfies Boards
