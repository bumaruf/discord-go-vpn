import type { Discord, Room, State } from './api'
import type { Tone } from './components/ui'
import { formatRate, since } from './format'
import { tunnelPill } from './summary'

export type DiscordStatus = { tone: Tone; text: string; description: string; failed: boolean }

const intro = 'Só o Discord sai pela VPN. O resto do PC segue na rede normal.'

function isUp(d: Discord): boolean {
  return d.healthy && d.tunneled
}

/**
 * The Discord card's badge and the line under its title: the header's pill in the card's words,
 * and a failure (the app's own call first, then the service's) in place of the description.
 */
export function discordStatus(state: State, now = Date.now(), callError = ''): DiscordStatus {
  const pill = tunnelPill(state)
  const d = state.discord
  let text = pill.text
  if (pill.tone === 'muted') text = 'Desligado'
  if (pill.tone === 'success') text = ['Conectado', since(d.since, now)].filter(Boolean).join(' ')
  const failure = callError || d.error
  if (failure) return { tone: pill.tone, text, description: failure, failed: true }
  return { tone: pill.tone, text, description: d.progress && !isUp(d) ? d.progress : intro, failed: false }
}

export type DiscordStat = { label: 'RTT' | 'Download' | 'Upload'; value: string; unit: string }

const none = { value: '—', unit: '' }

function rate(bytesPerSec: number) {
  const text = formatRate(bytesPerSec)
  const at = text.lastIndexOf(' ')
  return { value: text.slice(0, at), unit: text.slice(at + 1) }
}

/** The card's readings; download and upload only from a transport that meters traffic. */
export function discordStats(d: Discord): DiscordStat[] {
  const up = isUp(d)
  const stats: DiscordStat[] = [
    { label: 'RTT', ...(up && d.rtt_ms ? { value: String(d.rtt_ms), unit: 'ms' } : none) },
  ]
  if (d.metered) {
    stats.push({ label: 'Download', ...(up ? rate(d.down) : none) })
    stats.push({ label: 'Upload', ...(up ? rate(d.up) : none) })
  }
  return stats
}

/** The line under the home screen's title. */
export function onlineSummary(rooms: number): string {
  if (rooms === 0) return 'Ninguém online nas suas salas agora'
  if (rooms === 1) return '1 sala com gente online agora'
  return `${rooms} salas com gente online agora`
}

export function roomPresence(room: Room): string {
  const online = room.members.filter((m) => m.online).length
  return online === 0 ? 'ninguém online' : `${online} de ${room.max_members} online`
}
