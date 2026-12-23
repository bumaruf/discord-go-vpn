import type { Network, State } from '../../src/api'
import { App } from '../../src/App'
import { roomSummary } from '../../src/rooms'
import type { Actor } from '../actor'
import type { Api, Board, Boards } from '../board'
import { me, member, room, rooms, roomsUp, signedIn, withNameTaken } from '../samples'

const at = (screen: object) => ({ reopenedScreen: async () => JSON.stringify(screen) })

const [valheim, cs, minecraft] = rooms
// The third room off, as in the design.
const withState = (more: Partial<State>) => ({ state: async () => ({ ...signedIn, rooms_off: [minecraft.id], ...more }) })
const network = (n: Partial<Network>) => withState({ network: { ...roomsUp, paths: {}, addresses: [], ...n } })

const roomsBoard = (api: Partial<Api> = {}, play?: Board['play']): Board => ({
  render: () => <App />,
  api: { ...withState({}), ...at({ name: 'rooms' }), ...api },
  play,
})

const names = ['Lia', 'Caio', 'Duda', 'Téo', 'Bia', 'Nico', 'Maria Eduarda dos Santos Albuquerque', 'Gui', 'Isa', 'Leo', 'Malu']
const crowd = room('Campeonato de sexta à noite com todo mundo da firma', 'C4M9PE', '10.20.30.0/24', [
  member('Rafa', '10.20.30.200'),
  ...names.map((n, i) => member(n, `10.20.30.${i + 1}`, { owner: i === 0, online: i % 3 !== 2, switched_off: i % 6 === 5 })),
], { max_members: 16 })
const many = [crowd, ...rooms, ...Array.from({ length: 9 }, (_, i) => room(`Sala ${i + 1}`, `SAL00${i}`, `10.20.4${i}.0/24`, [
  member('Rafa', `10.20.4${i}.1`, { owner: true }),
]))]

const partyNames = Array.from({ length: 15 }, (_, i) => `Maximiliano Albuquer ${i + 1}`)
const party = room('Festa', 'F3S7AA', '10.20.31.0/24', [
  member('Rafa', '10.20.31.200'),
  ...partyNames.map((n, i) => member(n, `10.20.31.${i + 1}`)),
], { max_members: 16 })
const partySummary = roomSummary(party, me.id).text

const full = { ...valheim, members: [...valheim.members, ...['Téo', 'Bia', 'Nico', 'Gui'].map((n, i) => member(n, `10.20.3.${i + 5}`, { online: i % 2 === 0 }))] }
const everyPath: Partial<Api> = {
  rooms: async () => [{ ...full, members: full.members.map((m) => (m.nickname === 'Bia' ? { ...m, online: true } : m)) }, cs],
  ...withState({ network: { ...roomsUp, paths: { lia: 'lan', caio: 'internet', téo: 'trying', bia: 'internet', nico: 'server' } } }),
}
const explain = (text: string) => (actor: Actor) => actor.focus(text)
const longName = 'Maximiliano Albuquerques'
const named = (nickname: string, host_name?: string) => withState({ account: { ...me, nickname }, host_name })
const takenName: Partial<Api> = {
  rooms: async () => [withNameTaken(valheim, 'Rafa'), cs],
}
const refusal = (why: string): Partial<Api> => ({ updateNickname: () => Promise.reject(new Error(why)) })

const edit = (actor: Actor) => actor.click('Editar meu nome')
const type = (nickname: string) => async (actor: Actor) => {
  await edit(actor)
  await actor.fill('Seu apelido', nickname)
  await new Promise((painted) => requestAnimationFrame(painted))
}
const submit = (nickname: string) => async (actor: Actor) => {
  await type(nickname)(actor)
  await actor.click('Salvar')
}

export default {
  list: roomsBoard(),
  room: roomsBoard(at({ name: 'room', id: cs.id })),
  empty: roomsBoard({ rooms: async () => [] }),
  alone: roomsBoard({
    ...at({ name: 'room', id: minecraft.id }),
    ...withState({ rooms_off: [], network: { ...roomsUp, addresses: [...roomsUp.addresses!, '10.20.12.3/24'] } }),
  }),
  copied: roomsBoard({}, (actor) => actor.click('Copiar o nome de Lia, lia.shade')),
  crowded: roomsBoard({ rooms: async () => many, ...network({ addresses: ['10.20.30.200/24'], paths: { lia: 'lan', caio: 'internet' } }) }),
  gone: (() => {
    let list = rooms
    return roomsBoard({ ...at({ name: 'room', id: cs.id }), rooms: async () => list }, async (actor) => {
      await actor.click('Gerenciar a sala')
      list = rooms.filter((r) => r !== cs)
      actor.emit('rooms', null)
      await actor.click('Sair da sala')
      await actor.click('Fechar')
    })
  })(),
  'my-name-copied': roomsBoard({}, (actor) => actor.click('Copiar rafa.shade')),
  'my-ip-copied': roomsBoard({}, (actor) => actor.click('Copiar IP')),
  'my-name-long': roomsBoard(named(longName, 'maximiliano-albuquerques.shade')),
  'my-name-spaces': roomsBoard(named('Rafa Lima', 'rafa-lima.shade')),
  'name-taken': roomsBoard(takenName),
  'name-taken-long': roomsBoard({
    ...named(longName, 'maximiliano-albuquerques.shade'),
    rooms: async () => [
      withNameTaken({ ...valheim, members: valheim.members.map((m) => (m.nickname === 'Rafa' ? { ...m, nickname: longName } : m)) }, longName),
      cs,
    ],
  }),
  'name-taken-off': roomsBoard({ ...takenName, ...withState({ rooms_off: [valheim.id] }) }),
  nameless: roomsBoard(named(''), (actor) => actor.click('Agora não')),
  'nameless-editing': roomsBoard(named(''), async (actor) => {
    await actor.click('Agora não')
    await actor.click('Escolher apelido')
  }),
  eight: roomsBoard({ rooms: async () => [full, cs] }),
  paths: roomsBoard(everyPath),
  'path-lan-help': roomsBoard(everyPath, explain('rede local')),
  'path-internet-help': roomsBoard(everyPath, explain('direto (P2P)')),
  'path-trying-help': roomsBoard(everyPath, explain('tentando direto…')),
  'path-server-help': roomsBoard(everyPath, explain('pelo servidor')),
  'tip-manage': roomsBoard(at({ name: 'room', id: cs.id }), (actor) => actor.hover('Gerenciar a sala')),
  'tip-create': roomsBoard({}, (actor) => actor.hover('Criar sala')),
  'tip-copy-last': roomsBoard(everyPath, (actor) => actor.hover('Copiar o nome de Gui, gui.shade')),
  'tip-cut-name': roomsBoard({ rooms: async () => many }, (actor) => actor.hover(crowd.name)),
  'tip-cut-crowd': roomsBoard({ rooms: async () => [...rooms, party] }, (actor) => actor.hover(partySummary)),
  'eight-name-refused': roomsBoard(
    { rooms: async () => [full, cs], ...refusal('o endereço lia.shade já é de outra pessoa na sala Sexta do Valheim; escolha outro apelido') },
    submit('Lia'),
  ),
  'no-address': roomsBoard({ rooms: async () => [{ ...valheim, members: valheim.members.slice(1) }, cs] }),
  'edit-name': roomsBoard({}, edit),
  'edit-name-spaces': roomsBoard(named('Rafa Lima', 'rafa-lima.shade'), edit),
  'edit-name-typed': roomsBoard({}, type('Ráfa Lima')),
  'edit-name-long': roomsBoard({}, type(longName)),
  'edit-name-taken': roomsBoard(takenName, (actor) => actor.click('Mudar meu apelido')),
  'edit-name-off': roomsBoard(withState({ rooms_off: [valheim.id] }), edit),
  'edit-name-invalid': roomsBoard({}, submit('L')),
  'edit-name-no-address': roomsBoard({}, type('!!')),
  'edit-name-refused': roomsBoard(
    refusal('o endereço lia.shade já é de outra pessoa na sala Sexta do Valheim; escolha outro apelido'),
    submit('Lia'),
  ),
  'edit-name-refused-long': roomsBoard(
    refusal('o endereço maximiliano-albuquerques.shade já é de outra pessoa na sala Campeonato de sexta à noite da galera; escolha outro apelido'),
    submit(longName),
  ),
  'edit-name-server-down': roomsBoard(refusal('não consegui falar com o servidor: a conexão foi recusada'), submit('Rafael')),
  'room-off': roomsBoard({ ...at({ name: 'room', id: cs.id }), ...withState({ rooms_off: [cs.id] }) }),
  'room-off-member': roomsBoard(withState({ rooms_off: [valheim.id] })),
  'room-off-alone': roomsBoard(at({ name: 'room', id: minecraft.id })),
  'room-off-crowded': roomsBoard({ rooms: async () => many, ...withState({ rooms_off: [crowd.id] }) }),
  'room-connecting': roomsBoard({ rooms: async () => many, ...network({}) }),
  'room-failing': roomsBoard(network({ error: 'o servidor não respondeu' })),
  'switch-refused': roomsBoard({ switchRoom: () => Promise.reject(new Error('não consegui gravar os ajustes')) }, (actor) =>
    actor.click(`Conexão com a sala ${valheim.name}`),
  ),
  connecting: roomsBoard(network({ state: 'connecting' })),
  retrying: roomsBoard(network({ state: 'retrying', error: 'o servidor não respondeu' })),
  off: roomsBoard(network({ state: 'off' })),
  service: roomsBoard(network({ state: 'no_service' })),
  'service-stopped': roomsBoard(withState({ network: { state: 'no_service' }, service_stopped: true })),
  unavailable: roomsBoard(network({ state: 'unavailable' })),
  unloaded: roomsBoard({ rooms: () => Promise.reject(new Error('o servidor não respondeu')) }),
} satisfies Boards
