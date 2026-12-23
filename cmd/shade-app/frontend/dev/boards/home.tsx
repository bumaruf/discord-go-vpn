import type { Discord, Network, State } from '../../src/api'
import { App } from '../../src/App'
import type { Api, Board, Boards } from '../board'
import { discordOff, discordOn, member, room, rooms, roomsUp, signedIn } from '../samples'

const [valheim, cs, minecraft] = rooms
const chosen: State = { ...signedIn, rooms_off: [minecraft.id] }

const home = (more: Partial<State> = {}, api: Partial<Api> = {}, play?: Board['play']): Board => ({
  render: () => <App />,
  api: { state: async () => ({ ...chosen, ...more }), ...api },
  play,
})
const discord = (d: Partial<Discord>) => ({ discord: { ...discordOff, ...d } })
const network = (n: Partial<Network>) => ({ network: { ...roomsUp, paths: {}, addresses: [], ...n } })

const starting = { phase: 'starting', label: 'subindo' } as const
const everythingOff: Partial<State> = { discord: discordOff, rooms_off: rooms.map((r) => r.id) }
const reason = 'não consegui falar com o servidor shade.exemplo.com: o tempo de espera esgotou'

const crowd = room('Campeonato de sexta à noite com todo mundo da firma', 'C4M9PE', '10.20.30.0/24', [
  member('Rafa', '10.20.30.200'),
  ...['Lia', 'Caio', 'Duda', 'Maria Eduarda dos Santos Albuquerque', 'Bia', 'Nico'].map((n, i) =>
    member(n, `10.20.30.${i + 1}`, { owner: i === 0 }),
  ),
])
const quinta = room('Quinta do Lethal', 'Q7L5NX', '10.20.15.0/24', [member('Rafa', '10.20.15.4'), member('Bia', '10.20.15.1', { owner: true })])
const many = [...rooms, quinta, crowd, ...[1, 2, 3].map((n) => room(`Sala ${n}`, `SAL00${n}`, `10.20.4${n}.0/24`, [
  member('Rafa', `10.20.4${n}.1`, { owner: true }),
]))]
const inFour = { ...roomsUp, paths: {}, addresses: [...roomsUp.addresses!, '10.20.15.4/24', '10.20.30.200/24'] }

export default {
  on: home(),
  off: home(everythingOff),
  error: home(discord({ error: 'o serviço do Shade não respondeu neste PC' })),
  'error-long': home(discord({ error: reason })),
  service: home({ discord: discordOff, network: { state: 'no_service' }, service_stopped: true }),
  'service-missing': home({ discord: discordOff, network: { state: 'no_service' } }),
  'left-in-tunnel': home(discord({ left_in_tunnel: true })),
  'left-in-tunnel-failed': home(discord({ left_in_tunnel: true, error: reason })),
  'service-lost': home({ discord: { ...discordOff, left_in_tunnel: true }, network: { state: 'no_service' } }, {}, () =>
    // The notice about the service waits to see whether it comes back.
    new Promise((shown) => setTimeout(shown, 5000)),
  ),
  connecting: home(discord(starting)),
  'connecting-step': home(discord({ ...starting, progress: 'Instalando o WireSock…' })),
  reconnecting: home(discord({ phase: 'running', label: 'reconectando', tunneled: true, error: reason })),
  outside: home(discord({ phase: 'running', label: 'sem túnel', error: reason })),
  stopping: home({}, { discordDisconnect: async () => {} }, (actor) => actor.click('Discord no túnel')),
  warning: home({ discord: { ...discordOn, warning: 'O IPv6 ficou fora do túnel neste PC.' } }),
  windows: home({ discord: { ...discordOn, metered: false } }),
  'room-connecting': home(network({ addresses: roomsUp.addresses!.slice(0, 1) })),
  'rooms-retrying': home(network({ state: 'retrying', error: 'o servidor não respondeu' })),
  empty: home({ rooms_off: [] }, { rooms: async () => [] }),
  unavailable: home({ network: { state: 'unavailable' } }),
  unloaded: home({}, { rooms: () => Promise.reject(new Error('o servidor não respondeu')) }),
  four: home({ network: inFour }, { rooms: async () => [valheim, cs, minecraft, quinta] }),
  crowded: home({ network: inFour }, { rooms: async () => many }),
  // Turning everything on by hand, to watch the motion: npm run dev, /dev/?board=home/live.
  live: (() => {
    let state: State = { ...signedIn, ...everythingOff }
    let emit = (_: State) => {}
    const change = (more: Partial<State>, ms = 0) =>
      setTimeout(() => emit((state = { ...state, ...more })), ms)
    return home(
      {},
      {
        state: async () => state,
        discordConnect: async () => {
          change(discord(starting), 100)
          change({ discord: { ...discordOn, since: new Date().toISOString() } }, 2600)
        },
        discordDisconnect: async () => void change({ discord: discordOff }, 1500),
        switchRoom: async (id, on) => {
          const mine = rooms.find((r) => r.id === id)!.members[0].address
          const others = (state.network.addresses ?? []).filter((a) => !a.startsWith(mine))
          change({
            rooms_off: on ? state.rooms_off.filter((r) => r !== id) : [...state.rooms_off, id],
            network: { ...state.network, addresses: others },
          })
          if (on) change({ network: { ...state.network, addresses: [...others, `${mine}/24`] } }, 900)
        },
      },
      async (actor) => {
        emit = (s) => actor.emit('state', s)
        emit((state = { ...state, network: { ...roomsUp, paths: {}, addresses: [] } }))
      },
    )
  })(),
} satisfies Boards
