import type { Link, RoomPreview } from '../../src/api'
import { App } from '../../src/App'
import type { Actor } from '../actor'
import type { Api, Board, Boards } from '../board'
import { rooms, signedIn } from '../samples'

const found: RoomPreview = { name: 'Quinta do Lethal', code: 'Q7L5NX', owner_nickname: 'Bia', members: 2, max_members: 8 }
const refuse = (reason: string) => async () => Promise.reject(new Error(reason))

const board = (mode: 'create' | 'join', api: Partial<Api> = {}, play?: Board['play']): Board => ({
  render: () => <App />,
  api: { reopenedScreen: async () => JSON.stringify({ name: 'new', mode }), previewRoom: async () => found, ...api },
  play,
})
const lookUp = (actor: Actor) => actor.fill('Código da sala', found.code)
const joining = (previewRoom: Api['previewRoom']) => board('join', { previewRoom }, lookUp)

const linked = (link: Link): Board => board('join', { reopenedScreen: async () => '', takeLink: async () => link })
const foreign = (server_host: string) => linked({ code: 'Q2W7RT', server: `https://${server_host}`, server_host })

export default {
  create: board('create'),
  'create-refused': board(
    'create',
    { createRoom: refuse('você já é dono do máximo de salas; apague uma para criar outra') },
    async (actor) => {
      await actor.fill('Nome da sala', 'Quinta do Lethal')
      await actor.click('Criar e copiar convite')
    },
  ),
  join: board('join'),
  'half-typed': board('join', {}, (actor) => actor.press(...'Q7L5')),
  looking: joining(() => new Promise(() => {})),
  found: joining(async () => found),
  full: joining(async () => ({ ...found, name: 'Noite do Among', owner_nickname: 'Téo', members: 8 })),
  'long-name': joining(async () => ({
    ...found,
    name: 'Campeonato de sexta à noite com a firma!',
    owner_nickname: 'Maria Eduarda dos Santos Albuquerque',
    members: 32,
    max_members: 32,
  })),
  missing: joining(refuse('sala não encontrada; confira o código')),
  failed: joining(refuse('não consegui falar com o servidor; confira a sua internet')),
  'join-refused': board('join', { joinRoom: refuse('a sala está cheia') }, async (actor) => {
    await lookUp(actor)
    // The button waits for the room.
    await new Promise((resolve) => setTimeout(resolve, 100))
    await actor.click('Entrar na sala')
  }),
  'not-a-room-link': board('join', { openLink: async () => false }, (actor) =>
    actor.fill('Código da sala', 'https://exemplo.com'),
  ),
  'not-a-code': board('join', {}, (actor) => actor.fill('Código da sala', 'entra aí na sala')),
  link: linked({ code: found.code, server: signedIn.server, server_host: 'shade.exemplo.com' }),
  mine: linked({ code: rooms[0].code, server: signedIn.server, server_host: 'shade.exemplo.com' }),
  foreign: foreign('outro.exemplo.net'),
  'foreign-long': foreign('servidor-das-salas-do-campeonato-de-sexta.jogos.exemplo.net:8443'),
} satisfies Boards
