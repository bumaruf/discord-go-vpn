import type { State } from './api'

/** The login code split into its boxes, one digit each. */
export function codeBoxes(code: string): string[] {
  return code.replace(/\s/g, '').split('')
}

/** What a screen reader says for the boxes: the digits one by one. */
export function codeLabel(code: string): string {
  return `Código ${codeBoxes(code).join(' ')}`
}

/** A server without the https:// every server has. */
function bareServer(server: string): string {
  return server.replace(/^https:\/\//, '').replace(/\/+$/, '')
}

/** The server in "servidor: …". */
export function serverLabel(server: string, defaultServer: string): string {
  return bareServer(server.trim() || defaultServer)
}

function secondsLeft(expiry: number, now: number): number {
  return Math.max(0, Math.floor((expiry - now) / 1000))
}

function minutesAndSeconds(seconds: number): string {
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
}

/** The line under the code: the time left, or that the request expired. */
export function countdownText(expiresAt: string, now: number): string {
  const left = secondsLeft(Date.parse(expiresAt), now)
  if (left === 0) return 'O pedido expirou: peça um novo.'
  return `Esperando a confirmação · expira em ${minutesAndSeconds(left)}`
}

/** What a login QR carries, read by the Android app's reader and by the phone's camera alike. */
export function loginLink(server: string, code: string): string {
  return `shade://login?server=${encodeURIComponent(bareServer(server))}&code=${encodeURIComponent(code)}`
}

// The two minutes a login QR holds. Counted from the ask on this PC's clock, they cap the
// server's expires_at, which a clock off from the server's would misplace.
const loginQRLifetimeMs = 120_000

/** When, on this PC's clock, a login QR asked at askedAt stops holding. */
export function loginQRExpiry(expiresAt: string, askedAt: number): number {
  const lifetime = Date.parse(expiresAt) - askedAt
  return askedAt + (lifetime > 0 && lifetime < loginQRLifetimeMs ? lifetime : loginQRLifetimeMs)
}

/** The line under a login QR: the time left, or that the next one is coming. */
export function loginQRCountdown(expiry: number, now: number): string {
  const left = secondsLeft(expiry, now)
  if (left === 0) return 'Gerando outro QR…'
  return `Vale por mais ${minutesAndSeconds(left)}`
}

// QRs that expire right away, as on a clock just under two minutes ahead of the server's, are
// asked for again only this long after the last ask, not in a loop.
const loginQRRetryMs = 10_000

/** Whether to ask for another login QR: the one shown, asked at askedAt, expired. */
export function needsNewLoginQR(expiry: number, askedAt: number, now: number): boolean {
  return secondsLeft(expiry, now) === 0 && now - askedAt >= loginQRRetryMs
}

/**
 * What the sign-in screen tells someone a v1 install left a connection token for, which no
 * longer gets them in; nothing once they are signed in or already holding a signup link.
 */
export function v1Notice(state: Pick<State, 'logged_in' | 'saved_connection_token'>, invite: boolean): string | null {
  if (state.logged_in || invite || !state.saved_connection_token) return null
  return 'O Shade mudou: peça a quem te convidou um link para criar sua conta'
}
