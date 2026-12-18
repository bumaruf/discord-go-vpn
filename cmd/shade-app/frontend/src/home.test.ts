import { describe, expect, it } from 'vitest'
import type { Discord, NetworkState, Room, State } from './api'
import { discordStats, discordStatus, onlineSummary, roomPresence } from './home'

function discord(d: Partial<Discord> = {}): Discord {
  return {
    phase: 'idle',
    label: 'desligado',
    healthy: false,
    tunneled: false,
    rtt_ms: 0,
    metered: false,
    down: 0,
    up: 0,
    ...d,
  }
}

function state(d: Partial<Discord> = {}, network: NetworkState = 'connected'): State {
  return {
    logged_in: true,
    account: { id: 'me', email: 'lia@exemplo.com', nickname: 'Lia', role: 'user' },
    server: 'vpn-api.bumaruf.dev',
    default_server: 'vpn-api.bumaruf.dev',
    network: { state: network },
    discord: discord(d),
    version: 'dev',
    service_stopped: false,
  }
}

const up = { phase: 'running', label: 'conectado', healthy: true, tunneled: true } as const
const now = Date.parse('2026-12-18T12:00:00Z')
const intro = 'Só o Discord sai pela VPN. O resto do PC segue na rede normal.'

describe('discordStatus', () => {
  it('says how long the tunnel has been up, in green', () => {
    expect(discordStatus(state({ ...up, since: '2026-12-18T11:18:00Z' }), now)).toEqual({
      tone: 'success',
      text: 'Conectado há 42 min',
      description: intro,
      failed: false,
    })
  })

  it('says only "Conectado" when the service sent no start time', () => {
    expect(discordStatus(state(up), now).text).toBe('Conectado')
  })

  it('is grey and "Desligado" while the tunnel is off', () => {
    expect(discordStatus(state(), now)).toEqual({ tone: 'muted', text: 'Desligado', description: intro, failed: false })
  })

  it('shows the service label in amber and the progress while connecting', () => {
    expect(discordStatus(state({ phase: 'starting', label: 'subindo', progress: 'Pedindo acesso ao servidor…' }), now)).toEqual({
      tone: 'warning',
      text: 'Subindo',
      description: 'Pedindo acesso ao servidor…',
      failed: false,
    })
  })

  it('drops a leftover progress once the tunnel is up', () => {
    expect(discordStatus(state({ ...up, progress: 'Pedindo acesso ao servidor…' }), now).description).toBe(intro)
  })

  it('is red when the service is missing, whatever the last reading says', () => {
    expect(discordStatus(state(up, 'no_service'), now)).toEqual({
      tone: 'destructive',
      text: 'Serviço fora do ar',
      description: intro,
      failed: false,
    })
  })

  it('puts why the last start failed in place of the description', () => {
    const failed = state({ error: 'Não deu para falar com o servidor.', progress: 'Pedindo acesso ao servidor…' })
    expect(discordStatus(failed, now)).toEqual({
      tone: 'muted',
      text: 'Desligado',
      description: 'Não deu para falar com o servidor.',
      failed: true,
    })
  })

  it('puts a failed connect or disconnect call before the service error', () => {
    const status = discordStatus(state({ error: 'Não deu para falar com o servidor.' }), now, 'O serviço não respondeu.')
    expect(status).toMatchObject({ description: 'O serviço não respondeu.', failed: true })
  })
})

describe('discordStats', () => {
  it('shows RTT, download and upload while up on a transport that meters traffic', () => {
    expect(discordStats(discord({ ...up, rtt_ms: 38, metered: true, down: 150_000, up: 42_500 }))).toEqual([
      { label: 'RTT', value: '38', unit: 'ms' },
      { label: 'Download', value: '1,2', unit: 'Mb/s' },
      { label: 'Upload', value: '340', unit: 'kb/s' },
    ])
  })

  it('shows only RTT when the transport does not meter traffic', () => {
    expect(discordStats(discord({ ...up, rtt_ms: 38 }))).toEqual([{ label: 'RTT', value: '38', unit: 'ms' }])
  })

  it('shows dashes while the tunnel is not up', () => {
    expect(discordStats(discord({ phase: 'starting', label: 'subindo', rtt_ms: 38, metered: true, down: 9, up: 9 }))).toEqual([
      { label: 'RTT', value: '—', unit: '' },
      { label: 'Download', value: '—', unit: '' },
      { label: 'Upload', value: '—', unit: '' },
    ])
  })

  it('shows a dash for RTT before the first reading', () => {
    expect(discordStats(discord(up))[0]).toEqual({ label: 'RTT', value: '—', unit: '' })
  })
})

describe('onlineSummary', () => {
  it.each([
    [0, 'Ninguém online nas suas salas agora'],
    [1, '1 sala com gente online agora'],
    [2, '2 salas com gente online agora'],
  ])('says %i rooms with someone online', (count, text) => {
    expect(onlineSummary(count)).toBe(text)
  })
})

function room(max: number, ...online: boolean[]): Room {
  return {
    id: 'r',
    name: 'Sexta do Valheim',
    code: 'K7Q4MX',
    owner_id: 'm0',
    max_members: max,
    subnet: '10.20.1.0/24',
    created_at: '2026-12-01T12:00:00Z',
    members: online.map((on, i) => ({
      account_id: `m${i}`,
      nickname: `m${i}`,
      address: `10.20.1.${i + 1}`,
      owner: i === 0,
      online: on,
    })),
  }
}

describe('roomPresence', () => {
  it('counts the members online, me included, against the limit', () => {
    expect(roomPresence(room(8, true, true, true, false))).toBe('3 de 8 online')
  })

  it('says nobody is online', () => {
    expect(roomPresence(room(5, false, false))).toBe('ninguém online')
  })
})
