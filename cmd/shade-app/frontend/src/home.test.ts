import { describe, expect, it } from 'vitest'
import { discordOff, discordOn, rooms, signedIn } from '../dev/samples'
import type { Discord, Room, State } from './api'
import { askTunnel, headline, settleAsk, tunnelMeasures, tunnelStatus, tunnelSwitch, type TunnelKind } from './home'

const now = Date.parse('2026-12-18T12:00:00Z')

const withDiscord = (d: Partial<Discord>, more: Partial<State> = {}): State => ({
  ...signedIn,
  ...more,
  discord: { ...discordOff, ...d },
})
const starting = { phase: 'starting', label: 'subindo' } as const
const dropped = { phase: 'running', label: 'reconectando', tunneled: true, error: 'o servidor não respondeu' } as const
const gaveUp = { phase: 'running', label: 'sem túnel', error: 'o servidor não respondeu' } as const
const noService = { network: { state: 'no_service' } } as const

describe('tunnelStatus', () => {
  it.each<[string, State, TunnelKind, string]>([
    ['off', withDiscord({}), 'off', 'Desligado. O Discord está na rede normal.'],
    ['starting', withDiscord(starting), 'connecting', 'Conectando… abrindo o túnel e reabrindo o Discord dentro dele.'],
    [
      'on a step the service names',
      withDiscord({ ...starting, progress: 'Instalando o WireSock…' }),
      'connecting',
      'Instalando o WireSock…',
    ],
    ['running before it is up', withDiscord({ ...starting, phase: 'running' }), 'connecting', 'Conectando… abrindo o túnel e reabrindo o Discord dentro dele.'],
    [
      'up',
      withDiscord({ ...discordOn, since: '2026-12-18T11:18:00Z' }),
      'on',
      'Conectado há 42 min. Só o Discord passa pelo túnel; o resto do PC segue na rede normal.',
    ],
    [
      'up since no known time',
      withDiscord({ ...discordOn, since: undefined }),
      'on',
      'Conectado. Só o Discord passa pelo túnel; o resto do PC segue na rede normal.',
    ],
    ['up without Discord', withDiscord({ ...discordOn, tunneled: false, warning: 'não encontrei o Discord instalado' }), 'outside', 'O túnel subiu, mas o Discord não abriu dentro dele. Desligue e ligue de novo. Motivo: não encontrei o Discord instalado.'],
    ['up with a warning', withDiscord({ ...discordOn, warning: 'O IPv6 ficou de fora.' }), 'on', 'O IPv6 ficou de fora.'],
    ['dropped', withDiscord(dropped), 'reconnecting', 'Reconectando… O servidor não respondeu.'],
    ['dropped and trying again', withDiscord({ ...dropped, label: 'subindo' }), 'reconnecting', 'Reconectando… O servidor não respondeu.'],
    [
      'given up for now',
      withDiscord(gaveUp),
      'outside',
      'O Discord está na rede normal, e o app segue tentando. Motivo: o servidor não respondeu.',
    ],
    [
      'given up for now and trying again',
      withDiscord({ ...gaveUp, label: 'subindo' }),
      'outside',
      'O Discord está na rede normal, e o app segue tentando. Motivo: o servidor não respondeu.',
    ],
    [
      'up without Discord in it',
      withDiscord({ ...discordOn, tunneled: false }),
      'outside',
      'O túnel subiu, mas o Discord não abriu dentro dele. Desligue e ligue de novo.',
    ],
    ['going down', withDiscord({ ...discordOn, healthy: false, label: 'desligado' }), 'stopping', 'Desligando… o Discord volta para a rede normal.'],
    ['off after a start that failed', withDiscord({ error: 'o servidor não respondeu' }), 'failed', 'Não ligou: o servidor não respondeu.'],
    ['the service missing', withDiscord({}, noService), 'off', 'Sem o serviço do Shade, o túnel do Discord não liga.'],
    ['the service stopped', withDiscord({}, { ...noService, service_stopped: true }), 'off', 'Sem o serviço do Shade, o túnel do Discord não liga.'],
    [
      'the service gone with Discord in the tunnel',
      withDiscord({ left_in_tunnel: true }, noService),
      'off',
      'O Discord estava no túnel e pode estar sem internet. Se o serviço não voltar, feche o Discord por completo, também na bandeja, e abra de novo.',
    ],
    ['the service back, with Discord still where it was left', withDiscord({ left_in_tunnel: true }), 'off', 'Desligado. O Discord pode estar sem internet: feche-o por completo, também na bandeja, e abra de novo.'],
    [
      'a failed start, with Discord still where it was left',
      withDiscord({ left_in_tunnel: true, error: 'o servidor não respondeu' }),
      'failed',
      'Não ligou: o servidor não respondeu. O Discord pode estar sem internet: feche-o por completo, também na bandeja, e abra de novo.',
    ],
    [
      'given up for now, with Discord still where it was left',
      withDiscord({ ...gaveUp, left_in_tunnel: true }),
      'outside',
      'O app segue tentando. O Discord pode estar sem internet: feche-o por completo, também na bandeja, e abra de novo. Motivo: o servidor não respondeu.',
    ],
  ])('%s', (_, state, kind, line) => {
    expect(tunnelStatus(state, { now })).toMatchObject({ kind, line })
  })

  it('reads as the switch does', () => {
    const kinds: TunnelKind[] = ['off', 'stopping', 'connecting', 'reconnecting', 'outside', 'on', 'failed']
    expect(kinds.map((k) => tunnelSwitch[k])).toEqual(['off', 'off', 'connecting', 'connecting', 'connecting', 'on', 'error'])
  })

  it('puts a call that failed before the reason the service gave', () => {
    const state = withDiscord({ error: 'o servidor não respondeu' })
    expect(tunnelStatus(state, { callError: 'o serviço não respondeu' })).toMatchObject({
      kind: 'failed',
      line: 'Não ligou: o serviço não respondeu.',
      failed: true,
    })
  })

  it('says why it did not turn off, still on', () => {
    expect(tunnelStatus(withDiscord(discordOn), { callError: 'o serviço não respondeu' })).toMatchObject({
      kind: 'on',
      line: 'Não deu certo: o serviço não respondeu.',
      failed: true,
    })
  })
})

describe('what the person asked of the tunnel', () => {
  const off = withDiscord({ error: 'o servidor não respondeu' })
  const on = withDiscord(discordOn)

  it('shows at once, before the service answers', () => {
    expect(tunnelStatus(off, { ask: askTunnel(null, true, off) })).toMatchObject({ kind: 'connecting', failed: false })
    expect(tunnelStatus(on, { ask: askTunnel(null, false, on) })).toMatchObject({ kind: 'stopping', failed: false })
  })

  it('ends when the service starts, so a start that fails shows why', () => {
    const ask = askTunnel(null, true, off)
    expect(settleAsk(ask, off)).toBe(ask)
    expect(settleAsk(ask, withDiscord(starting))).toBeNull()
  })

  it('ends when the tunnel is down', () => {
    const ask = askTunnel(null, false, on)
    expect(settleAsk(ask, on)).toBe(ask)
    expect(settleAsk(ask, withDiscord({}))).toBeNull()
  })

  it('waits for each click to reach the service, in order', () => {
    const idle = withDiscord({})
    let ask: ReturnType<typeof settleAsk> = askTunnel(null, false, on)
    ask = askTunnel(ask, true, on)
    ask = askTunnel(ask, false, on)
    for (const state of [on, idle, withDiscord(starting)]) {
      ask = settleAsk(ask, state)
      expect(tunnelStatus(state, { ask }).kind).toBe('stopping')
    }
    expect(settleAsk(ask, idle)).toBeNull()
  })

  it('turned on again while it goes down, stays on until it starts', () => {
    const idle = withDiscord({})
    let ask: ReturnType<typeof settleAsk> = askTunnel(askTunnel(null, false, on), true, on)
    for (const state of [on, idle]) {
      ask = settleAsk(ask, state)
      expect(tunnelStatus(state, { ask }).kind).toBe('connecting')
    }
    expect(settleAsk(ask, withDiscord(starting))).toBeNull()
  })

  it('ends with the tunnel up again, even when the window missed it going down', () => {
    const ask = askTunnel(askTunnel(null, false, on), true, on)
    expect(settleAsk(ask, on)).toBe(ask)
    expect(settleAsk(ask, withDiscord({ ...discordOn, since: '2026-12-18T11:59:59Z' }))).toBeNull()
  })

  it('ends when the service is gone', () => {
    expect(settleAsk(askTunnel(null, true, off), withDiscord({}, noService))).toBeNull()
  })
})

describe('tunnelMeasures', () => {
  it('shows RTT, download and upload on a transport that meters traffic', () => {
    expect(tunnelMeasures({ ...discordOn, rtt_ms: 38, down: 150_000, up: 42_500 })).toEqual([
      { kind: 'rtt', value: '38 ms' },
      { kind: 'download', value: '1,2 Mb/s' },
      { kind: 'upload', value: '340 kb/s' },
    ])
  })

  it('shows only RTT where traffic is not metered, as on Windows', () => {
    expect(tunnelMeasures({ ...discordOn, metered: false }).map((m) => m.kind)).toEqual(['rtt'])
  })

  it('shows a dash before the first RTT', () => {
    expect(tunnelMeasures({ ...discordOn, rtt_ms: 0 })[0]).toEqual({ kind: 'rtt', value: '—' })
  })

  it('shows nothing before the first reading, which tells what the transport meters', () => {
    expect(tunnelMeasures({ ...discordOn, metered: false, rtt_ms: 0 })).toEqual([])
  })
})

describe('headline', () => {
  const [valheim, cs, minecraft] = rooms
  const addresses = ['10.20.3.4/24', '10.20.8.2/24']
  const connected = { state: 'connected', addresses } as const
  const say = (state: State, list: Room[] | null = rooms) => {
    const { text, tone, live } = headline(state, tunnelStatus(state), list)
    return [text, tone, live]
  }
  const off2 = { rooms_off: [valheim.id, cs.id, minecraft.id] }

  it.each<[string, State, Room[] | null, [string, string, boolean]]>([
    ['all as chosen', withDiscord(discordOn, { network: connected, rooms_off: [minecraft.id] }), rooms, ['Discord no túnel · 2 salas ligadas', 'success', false]],
    ['one room', withDiscord({}, { network: connected, rooms_off: [cs.id, minecraft.id] }), rooms, ['Túnel desligado · 1 sala ligada', 'success', false]],
    ['no room on', withDiscord(discordOn, off2), rooms, ['Discord no túnel · nenhuma sala ligada', 'success', false]],
    ['nothing on', withDiscord({}, off2), rooms, ['Tudo desligado', 'muted', false]],
    ['nothing on, going down', withDiscord({ phase: 'running', label: 'desligado' }, off2), rooms, ['Desligando o túnel… · nenhuma sala ligada', 'muted', false]],
    ['a room on its way', withDiscord(discordOn, { network: connected }), rooms, ['Discord no túnel · 2 salas ligadas', 'warning', true]],
    ['only rooms on their way', withDiscord({}, { network: { state: 'connecting' } }), rooms, ['Túnel desligado · conectando as salas…', 'warning', true]],
    ['only one room on its way', withDiscord({}, { network: { state: 'connecting' }, rooms_off: [cs.id, minecraft.id] }), rooms, ['Túnel desligado · conectando a sala…', 'warning', true]],
    ['Discord connecting', withDiscord(starting, off2), rooms, ['Conectando o Discord… · nenhuma sala ligada', 'warning', true]],
    ['Discord reconnecting', withDiscord(dropped, off2), rooms, ['Reconectando o Discord… · nenhuma sala ligada', 'warning', true]],
    ['Discord back outside', withDiscord(gaveUp, off2), rooms, ['Discord fora do túnel · nenhuma sala ligada', 'warning', true]],
    ['the tunnel failed', withDiscord({ error: 'x' }, { network: connected, rooms_off: [minecraft.id] }), rooms, ['O túnel não ligou · 2 salas ligadas', 'destructive', false]],
    ['no rooms', withDiscord(discordOn), [], ['Discord no túnel', 'success', false]],
    ['no rooms and the tunnel off', withDiscord({}), [], ['Tudo desligado', 'muted', false]],
    ['rooms not loaded yet', withDiscord({}), null, ['Túnel desligado', 'muted', false]],
    ['a server without rooms', withDiscord({}, { network: { state: 'unavailable' } }), rooms, ['Tudo desligado', 'muted', false]],
    ['the service stopped', withDiscord({}, { ...noService, service_stopped: true }), rooms, ['Serviço parado · nada liga até reiniciar', 'destructive', false]],
    ['the service missing', withDiscord({}, noService), rooms, ['Serviço fora do ar · nada liga até ele voltar', 'destructive', false]],
  ])('%s', (_, state, list, want) => {
    expect(say(state, list)).toEqual(want)
  })
})
