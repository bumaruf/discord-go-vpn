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

function secondsLeft(expiresAt: string, now: number): number {
  return Math.max(0, Math.floor((Date.parse(expiresAt) - now) / 1000))
}

function minutesAndSeconds(seconds: number): string {
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
}

/** The line under the code: the time left, or that the request expired. */
export function countdownText(expiresAt: string, now: number): string {
  const left = secondsLeft(expiresAt, now)
  if (left === 0) return 'O pedido expirou: peça um novo.'
  return `Esperando a confirmação · expira em ${minutesAndSeconds(left)}`
}

/** What a login QR carries, read by the Android app's reader and by the phone's camera alike. */
export function loginLink(server: string, code: string): string {
  return `shade://login?server=${encodeURIComponent(bareServer(server))}&code=${encodeURIComponent(code)}`
}

/** The line under a login QR: the time left, or that the next one is coming. */
export function loginQRCountdown(expiresAt: string, now: number): string {
  const left = secondsLeft(expiresAt, now)
  if (left === 0) return 'Gerando outro QR…'
  return `Vale por mais ${minutesAndSeconds(left)}`
}

// A QR that arrives already expired, as on a clock ahead of the server's, is asked for again
// only this long after the last ask, not in a loop.
const loginQRRetryMs = 10_000

/** Whether to ask for another login QR: the one shown, asked at askedAt, expired. */
export function needsNewLoginQR(expiresAt: string, askedAt: number, now: number): boolean {
  return secondsLeft(expiresAt, now) === 0 && now - askedAt >= loginQRRetryMs
}
