import type { Room } from '../../src/api'
import { App } from '../../src/App'
import type { Api, Board, Boards } from '../board'
import { member, room, rooms } from '../samples'

const [valheim, cs] = rooms

const roomBoard = (shown: Room, play: Board['play'], api: Partial<Api> = {}): Board => ({
  render: () => <App />,
  api: {
    rooms: async () => [shown, ...rooms.filter((r) => r.id !== shown.id)],
    reopenedScreen: async () => JSON.stringify({ name: 'room', id: shown.id }),
    ...api,
  },
  play,
})
const manage = (shown: Room, api: Partial<Api> = {}, ...clicks: string[]) =>
  roomBoard(
    shown,
    async (actor) => {
      for (const name of ['Gerenciar a sala', ...clicks]) await actor.click(name)
    },
    api,
  )
const refused = (message: string) => () => Promise.reject(new Error(message))

const names = ['Lia', 'Caio', 'Maria Eduarda dos Santos Albuquerque', 'Téo', 'Bia', 'Nico', 'Gui', 'Isa', 'Leo', 'Malu']
const crowd = room('Campeonato de sexta à noite com a firma', 'C4M9PE', '10.20.30.0/24', [
  member('Rafa', '10.20.30.200', { owner: true }),
  ...names.map((n, i) => member(n, `10.20.30.${i + 1}`, { online: i % 3 !== 2, switched_off: i % 6 === 5 })),
], { max_members: 12 })
const alone = room('Minecraft da firma', 'H9P3ZD', '10.20.12.0/24', [member('Rafa', '10.20.12.3', { owner: true })])

export default {
  drawer: manage(cs),
  crowded: manage(crowd),
  alone: manage(alone),
  kick: manage(cs, {}, 'Tirar Duda da sala'),
  transfer: manage(cs, {}, 'Passar a sala para Duda'),
  'transfer-long': manage(crowd, {}, `Passar a sala para ${names[2]}`),
  'transfer-refused': manage(
    cs,
    { transferRoom: refused('essa pessoa não está na sala') },
    'Passar a sala para Duda',
    'Passar',
  ),
  'limit-refused': manage(cs, { updateRoom: refused('não consegui falar com o banco agora; tente de novo em instantes') }, '16'),
  'code-refused': manage(cs, { rotateCode: refused('não consegui falar com o servidor') }, 'Trocar o código'),
  'code-changed': (() => {
    let list = rooms
    const changed = { ...cs, code: 'W5J8QZ' }
    const rotateCode = async () => {
      list = rooms.map((r) => (r === cs ? changed : r))
      return changed
    }
    return manage(cs, { rooms: async () => list, rotateCode }, 'Trocar o código')
  })(),
  delete: manage(cs, {}, 'Apagar sala'),
  'delete-refused': manage(cs, { deleteRoom: refused('não consegui falar com o servidor') }, 'Apagar sala', 'Apagar sala'),
  leave: roomBoard(valheim, (actor) => actor.click('Sair da sala')),
  'leave-refused': roomBoard(
    valheim,
    async (actor) => {
      await actor.click('Sair da sala')
      await new Promise((painted) => requestAnimationFrame(painted))
      document.querySelector<HTMLElement>('[role="dialog"] [type="submit"]')!.click()
    },
    { leaveRoom: refused('não consegui falar com o servidor') },
  ),
} satisfies Boards
