import type { Discord, Room, State } from './api'
import type { SwitchState } from './components/Switch'
import { formatRate, sentence, since, withFullStop } from './format'
import { roomSwitch, serviceDown } from './rooms'

/**
 * Where Discord's tunnel is. "outside" is a tunnel still wanted with Discord on the normal
 * network: it never came up, was given up for now, or Discord didn't open in it.
 */
export type TunnelKind = 'off' | 'stopping' | 'connecting' | 'reconnecting' | 'outside' | 'on' | 'failed'

export const tunnelSwitch: Record<TunnelKind, SwitchState> = {
  off: 'off',
  stopping: 'off',
  connecting: 'connecting',
  reconnecting: 'connecting',
  outside: 'connecting',
  on: 'on',
  failed: 'error',
}

/** The card's state and the line under its title; failed says the line is an error. */
export type TunnelStatus = { kind: TunnelKind; line: string; failed: boolean }

const phaseOf = (state: State) => (state.discord.phase === 'idle' ? 'idle' : 'busy')

/**
 * What the person asked of the tunnel, until the service shows it. It takes the clicks one at a
 * time, so due holds the phases still to come, in order. since tells the tunnel that was up apart
 * from the next one, when the phases between them went by unseen.
 */
export type TunnelAsk = { on: boolean; due: ('idle' | 'busy')[]; since?: string }

export function askTunnel(last: TunnelAsk | null, on: boolean, state: State): TunnelAsk {
  const due = last?.due ?? []
  const next = on ? 'busy' : 'idle'
  return {
    on,
    due: (due.at(-1) ?? phaseOf(state)) === next ? due : [...due, next],
    since: last ? last.since : state.discord.since,
  }
}

/** What is left of an ask once the service is in this state. */
export function settleAsk(ask: TunnelAsk | null, state: State): TunnelAsk | null {
  if (!ask || serviceDown(state)) return null
  if (ask.on && state.discord.healthy && state.discord.since !== ask.since) return null
  const due = ask.due[0] === phaseOf(state) ? ask.due.slice(1) : ask.due
  if (due.length === 0) return null
  return due === ask.due ? ask : { ...ask, due }
}

const lines = {
  off: 'Desligado. O Discord está na rede normal.',
  stopping: 'Desligando… o Discord volta para a rede normal.',
  connecting: 'Conectando… abrindo o túnel e reabrindo o Discord dentro dele.',
  noService: 'Sem o serviço do Shade, o túnel do Discord não liga.',
  leftInTunnel:
    'O Discord estava no túnel e pode estar sem internet. Se o serviço não voltar, feche o Discord por completo, também na bandeja, e abra de novo.',
  reopen: 'O Discord pode estar sem internet: feche-o por completo, também na bandeja, e abra de novo.',
}

/** The tunnel as the card shows it; callError is why the last click failed. */
export function tunnelStatus(
  state: State,
  { ask = null, callError = '', now = Date.now() }: { ask?: TunnelAsk | null; callError?: string; now?: number } = {},
): TunnelStatus {
  const at = (kind: TunnelKind, line: string, failed = false) => ({ kind, line, failed })
  if (serviceDown(state)) return at('off', state.discord.left_in_tunnel ? lines.leftInTunnel : lines.noService)
  if (ask) return ask.on ? at('connecting', lines.connecting) : at('stopping', lines.stopping)
  if (phaseOf(state) === 'idle') {
    const why = callError || state.discord.error
    const left = state.discord.left_in_tunnel
    if (why) return at('failed', [`Não ligou: ${withFullStop(why)}`, left && lines.reopen].filter(Boolean).join(' '), true)
    return at('off', left ? `Desligado. ${lines.reopen}` : lines.off)
  }
  const running = runningStatus(state.discord, now)
  return callError ? at(running.kind, `Não deu certo: ${withFullStop(callError)}`, true) : at(running.kind, running.line)
}

function runningStatus(d: Discord, now: number): { kind: TunnelKind; line: string } {
  if (d.healthy && d.tunneled) {
    const connected = ['Conectado', since(d.since, now)].filter(Boolean).join(' ')
    return {
      kind: 'on',
      line: d.warning || `${connected}. Só o Discord passa pelo túnel; o resto do PC segue na rede normal.`,
    }
  }
  if (d.healthy) {
    const why = d.warning && ` Motivo: ${withFullStop(d.warning)}`
    return { kind: 'outside', line: `O túnel subiu, mas o Discord não abriu dentro dele. Desligue e ligue de novo.${why ?? ''}` }
  }
  // statustext's word for a tunnel on its way down, whoever turned it off.
  if (d.label === 'desligado') return { kind: 'stopping', line: lines.stopping }
  // The error of the last attempt outlives it, so the line stays put while the service tries again.
  if (d.error && d.tunneled) return { kind: 'reconnecting', line: `Reconectando… ${sentence(d.error)}` }
  if (d.error && d.left_in_tunnel)
    return { kind: 'outside', line: `O app segue tentando. ${lines.reopen} Motivo: ${withFullStop(d.error)}` }
  if (d.error)
    return { kind: 'outside', line: `O Discord está na rede normal, e o app segue tentando. Motivo: ${withFullStop(d.error)}` }
  return { kind: 'connecting', line: d.progress || lines.connecting }
}

type TunnelMeasure = { kind: 'rtt' | 'download' | 'upload'; value: string }

/** The readings of a tunnel that is on; download and upload only from a transport that meters traffic. */
export function tunnelMeasures(d: Discord): TunnelMeasure[] {
  const rtt: TunnelMeasure = { kind: 'rtt', value: d.rtt_ms ? `${d.rtt_ms} ms` : '—' }
  if (!d.metered) return d.rtt_ms ? [rtt] : []
  return [rtt, { kind: 'download', value: formatRate(d.down) }, { kind: 'upload', value: formatRate(d.up) }]
}

const tunnelWords: Record<TunnelKind, string> = {
  off: 'Túnel desligado',
  stopping: 'Desligando o túnel…',
  connecting: 'Conectando o Discord…',
  reconnecting: 'Reconectando o Discord…',
  outside: 'Discord fora do túnel',
  on: 'Discord no túnel',
  failed: 'O túnel não ligou',
}

export type HeadlineTone = 'success' | 'warning' | 'destructive' | 'muted'

/** The screen's title: what is on, in the color of its worst state. live: something is still on its way. */
export function headline(
  state: State,
  tunnel: TunnelStatus,
  rooms: Room[] | null,
): { text: string; tone: HeadlineTone; live: boolean } {
  if (serviceDown(state)) {
    const text = state.service_stopped
      ? 'Serviço parado · nada liga até reiniciar'
      : 'Serviço fora do ar · nada liga até ele voltar'
    return { text, tone: 'destructive', live: false }
  }
  const switches = state.network.state === 'unavailable' ? [] : (rooms ?? []).map((r) => roomSwitch(r, state))
  const on = switches.filter((s) => s === 'on').length
  const connecting = switches.filter((s) => s === 'connecting').length
  const discord = tunnelSwitch[tunnel.kind]

  const nothing = tunnel.kind === 'off' && on + connecting === 0
  const known = rooms !== null || state.network.state === 'unavailable'
  const text =
    nothing && known
      ? 'Tudo desligado'
      : [tunnelWords[tunnel.kind], switches.length > 0 && roomWords(on, connecting)].filter(Boolean).join(' · ')

  if (discord === 'error') return { text, tone: 'destructive', live: false }
  if (discord === 'connecting' || connecting > 0) return { text, tone: 'warning', live: true }
  return { text, tone: discord === 'on' || on > 0 ? 'success' : 'muted', live: false }
}

function roomWords(on: number, connecting: number): string {
  if (on === 0 && connecting > 0) return connecting === 1 ? 'conectando a sala…' : 'conectando as salas…'
  if (on === 0) return 'nenhuma sala ligada'
  return on === 1 ? '1 sala ligada' : `${on} salas ligadas`
}
