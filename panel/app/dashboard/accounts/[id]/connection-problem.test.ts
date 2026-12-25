import { describe, expect, it } from 'vitest'
import { accountView, joinedRoom, listedDevice } from '../fake-account'
import { connectionProblem, statusLine } from './connection-problem'
import type { HistoryEvent } from './history'

const now = new Date('2026-12-24T15:00:00Z')

const event = (change: Partial<HistoryEvent>): HistoryEvent => ({
  id: 'e1',
  at: '2026-12-24T01:40:00Z',
  action: 'suspendAccount',
  target: 'a1',
  ok: true,
  text: '',
  actor: 'Você',
  result: null,
  ...change,
})

const blocked = (name: string) => listedDevice(name, { blockedAt: '2026-12-24T14:08:00Z' })

describe('connectionProblem', () => {
  it('finds none in an account that can connect', () => {
    expect(connectionProblem(accountView(), [], now)).toBeNull()
  })

  it('says who suspended the account and when, and reactivates it', () => {
    const suspended = accountView({ problem: 'suspended', suspended: true })
    const events = [
      event({ id: 'failed', at: '2026-12-24T14:00:00Z', ok: false }),
      event({}),
      event({ id: 'older', at: '2026-12-01T00:00:00Z', actor: 'Lia' }),
    ]
    expect(connectionProblem(suspended, events, now)).toEqual({
      tone: 'error',
      title: 'Conta suspensa',
      description:
        'Você suspendeu esta conta ontem às 22:40. Ela só volta a entrar quando você reativar.',
      fix: 'reactivate',
    })
    expect(connectionProblem(suspended, null, now)?.description).toBe(
      'Ela só volta a entrar quando você reativar.',
    )
    expect(connectionProblem(suspended, [event({ actor: null })], now)?.description).toBe(
      'Ela foi suspensa ontem às 22:40. Ela só volta a entrar quando você reativar.',
    )
  })

  it('says which device is blocked when it is the only one, and unblocks it', () => {
    const device = blocked('gabi-pc')
    const account = accountView({ problem: 'all-blocked', devices: [device] })
    const events = [event({ action: 'blockDevice', target: 'gabi-pc', actor: 'Rafa' })]
    expect(connectionProblem(account, events, now)).toEqual({
      tone: 'error',
      title: 'Gabi não consegue conectar',
      description:
        'Rafa bloqueou gabi-pc hoje às 11:08. No app aparece que o dispositivo foi bloqueado pelo administrador.',
      fix: [device],
    })
    expect(connectionProblem(account, [], now)?.description).toContain(
      'O dispositivo gabi-pc foi bloqueado hoje às 11:08.',
    )
  })

  it('offers to unblock each of several', () => {
    const devices = [blocked('pc'), blocked('note')]
    const problem = connectionProblem(accountView({ problem: 'all-blocked', devices }), [], now)
    expect(problem?.description).toContain('Os dispositivos pc e note estão bloqueados.')
    expect(problem?.fix).toEqual(devices)
  })

  it('only warns while the account still connects some other way', () => {
    const devices = [blocked('pc'), listedDevice('note')]
    expect(
      connectionProblem(accountView({ problem: 'some-blocked', devices }), [], now),
    ).toMatchObject({ tone: 'warning', title: 'pc não consegue conectar', fix: [devices[0]] })

    const inRooms = accountView({ problem: 'all-blocked', connected: true, devices: [devices[0]] })
    expect(connectionProblem(inRooms, [], now)).toMatchObject({ tone: 'warning' })
  })
})

describe('statusLine', () => {
  const online = listedDevice('pc')
  it.each([
    [
      'connected',
      accountView({ connected: true, tunnels: [online], rooms: [joinedRoom('CS', true)] }),
      'Conectada · Discord e 1 sala',
    ],
    [
      'rooms off',
      accountView({ connected: true, roomsOnline: true }),
      'Conectada · salas desligadas',
    ],
    [
      'suspended',
      accountView({ problem: 'suspended' }),
      'Suspensa · não entra no app, no túnel nem nas salas',
    ],
    [
      'one blocked',
      accountView({ problem: 'all-blocked', devices: [blocked('pc')] }),
      'Desconectada · o único dispositivo está bloqueado',
    ],
    [
      'all blocked',
      accountView({ problem: 'all-blocked', devices: [blocked('pc'), blocked('note')] }),
      'Desconectada · todos os dispositivos estão bloqueados',
    ],
    [
      'offline',
      accountView({ lastSeenAt: '2026-12-22T00:00:00Z' }),
      'Desconectada · vista há 3 dias',
    ],
    ['never seen', accountView(), 'Desconectada · nunca usou o túnel do Discord'],
  ])('describes an account %s', (_, account, line) => {
    expect(statusLine(account, now)).toBe(line)
  })
})
