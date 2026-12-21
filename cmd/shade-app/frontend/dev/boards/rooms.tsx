import type { Network, State } from '../../src/api'
import { App } from '../../src/App'
import type { Api, Board, Boards } from '../board'
import { member, room, rooms, roomsUp, signedIn } from '../samples'

const at = (screen: object) => ({ reopenedScreen: async () => JSON.stringify(screen) })

const roomsBoard = (api: Partial<Api> = {}, play?: Board['play']): Board => ({
  render: () => <App />,
  api: { ...at({ name: 'rooms' }), ...api },
  play,
})
const withState = (more: Partial<State>) => ({ state: async () => ({ ...signedIn, ...more }) })
const network = (n: Partial<Network>) => withState({ network: { ...roomsUp, direct: [], ...n } })

const names = ['Lia', 'Caio', 'Duda', 'Téo', 'Bia', 'Nico', 'Maria Eduarda dos Santos Albuquerque', 'Gui', 'Isa', 'Leo', 'Malu']
const crowd = room('Campeonato de sexta à noite com todo mundo da firma', 'C4M9PE', '10.20.30.0/24', [
  member('Rafa', '10.20.30.200'),
  ...names.map((n, i) => member(n, `10.20.30.${i + 1}`, { owner: i === 0, online: i % 3 !== 2, switched_off: i % 6 === 5 })),
], { max_members: 16 })
const many = [crowd, ...rooms, ...Array.from({ length: 9 }, (_, i) => room(`Sala ${i + 1}`, `SAL00${i}`, `10.20.4${i}.0/24`, [
  member('Rafa', `10.20.4${i}.1`, { owner: true }),
]))]

export default {
  list: roomsBoard(),
  room: roomsBoard(at({ name: 'room', id: rooms[1].id })),
  empty: roomsBoard({ rooms: async () => [] }),
  alone: roomsBoard(at({ name: 'room', id: rooms[2].id })),
  copied: roomsBoard({}, (actor) => actor.click('Copiar o IP de Lia, 10.20.3.1')),
  crowded: roomsBoard({ rooms: async () => many }),
  gone: (() => {
    let list = rooms
    return roomsBoard({ ...at({ name: 'room', id: rooms[1].id }), rooms: async () => list }, async (actor) => {
      await actor.click('Gerenciar a sala')
      list = rooms.filter((r) => r !== rooms[1])
      actor.emit('rooms', null)
      await actor.click('Sair da sala')
      await actor.click('Fechar')
    })
  })(),
  connecting: roomsBoard(network({ state: 'connecting' })),
  retrying: roomsBoard(network({ state: 'retrying', error: 'o servidor não respondeu' })),
  off: roomsBoard(network({ state: 'off' })),
  service: roomsBoard(network({ state: 'no_service' })),
  'service-stopped': roomsBoard(withState({ network: { state: 'no_service' }, service_stopped: true })),
  unavailable: roomsBoard(network({ state: 'unavailable' })),
  unloaded: roomsBoard({ rooms: () => Promise.reject(new Error('o servidor não respondeu')) }),
  manage: roomsBoard(at({ name: 'room', id: rooms[1].id }), (actor) => actor.click('Gerenciar a sala')),
  leave: roomsBoard({}, (actor) => actor.click('Sair da sala')),
  new: roomsBoard(at({ name: 'new', mode: 'create' })),
} satisfies Boards
