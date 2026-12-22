/** What is wrong with an email, which the field says before the server is asked; empty when nothing is. */
export function emailError(typed: string): string {
  const email = typed.trim()
  if (!email) return 'Digite o seu e-mail.'
  if (/\s/.test(email)) return 'Confira o e-mail: ele não pode ter espaços.'
  const at = email.lastIndexOf('@')
  if (at < 0) return 'Confira o e-mail: falta o @.'
  if (at === 0) return 'Confira o e-mail: falta o que vem antes do @.'
  if (!/^[^.]+(\.[^.]+)+$/.test(email.slice(at + 1))) return 'Confira o e-mail: falta o domínio, como exemplo.com.'
  return ''
}

export function nicknameError(typed: string): string {
  const { length } = typed.trim()
  if (length === 0) return 'Escolha um apelido para as salas.'
  return length === 1 ? 'O apelido precisa ter pelo menos 2 caracteres.' : ''
}

/** The line under the title of the sign-in screen. room is the code of a room link waiting for the account. */
export function loginIntro({ keyAsked, v1, room }: { keyAsked: boolean; v1: boolean; room?: string }): string {
  if (keyAsked) return 'Este e-mail ainda não tem conta. Cole a chave de acesso que te mandaram.'
  if (v1) return 'Você já usava o Shade neste PC: digite o seu e-mail, e o seu acesso antigo vale como chave.'
  if (room) return `Digite o seu e-mail, e depois você entra na sala ${room}.`
  return 'Sem senha: mandamos um código para o seu e-mail.'
}

/** The access key, or the v1 token, in what was pasted; the Go side checks it. */
export function keyInText(text: string): string {
  return text.match(/\bSHADE(-[A-Z0-9]{4}){3}\b|dgv1_[\w-]+/i)?.[0] ?? ''
}

export const loginCodeLength = 6

/** The digit a typed character is, or empty. */
export const digit = (typed: string): string => (/^[0-9]$/.test(typed) ? typed : '')

/** The login code in what was pasted, "482 913" included; empty when there is none. */
export function pastedLoginCode(text: string): string {
  const alone = text.match(/(?<!\d)\d{6}(?!\d)/)?.[0]
  const digits = text.replace(/\D/g, '')
  return alone ?? (digits.length === loginCodeLength ? digits : '')
}

/** How long before another code can be asked for: the first one is usually on its way. */
export const resendWaitMs = 30_000

export function resendText(waitMs: number): string {
  return waitMs > 0 ? `Reenviar em ${minutesAndSeconds(Math.ceil(waitMs / 1000))}` : 'Reenviar código'
}

/** A code split into its boxes, one digit each. */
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

// Counted from the ask on this PC's clock, a lifetime caps the server's expires_at, which a clock
// off from the server's would misplace.
function localExpiry(expiresAt: string, askedAt: number, lifetimeMs: number): number {
  const lifetime = Date.parse(expiresAt) - askedAt
  return askedAt + (lifetime > 0 && lifetime < lifetimeMs ? lifetime : lifetimeMs)
}

const loginRequestLifetimeMs = 10 * 60_000

/** When, on this PC's clock, a login request asked at askedAt stops holding. */
export function loginRequestExpiry(expiresAt: string, askedAt: number): number {
  return localExpiry(expiresAt, askedAt, loginRequestLifetimeMs)
}

export function requestExpired(expiry: number, now: number): boolean {
  return secondsLeft(expiry, now) === 0
}

export const expiredText = 'O código venceu. Peça outro.'

/** What a login QR carries, read by the Android app's reader and by the phone's camera alike. */
export function loginLink(server: string, code: string): string {
  return `shade://login?server=${encodeURIComponent(bareServer(server))}&code=${encodeURIComponent(code)}`
}

const loginQRLifetimeMs = 120_000

/** When, on this PC's clock, a login QR asked at askedAt stops holding. */
export function loginQRExpiry(expiresAt: string, askedAt: number): number {
  return localExpiry(expiresAt, askedAt, loginQRLifetimeMs)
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
