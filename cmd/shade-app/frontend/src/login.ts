import type { State } from './api'

/** The login code split into its boxes, one digit each. */
export function codeBoxes(code: string): string[] {
  return code.replace(/\s/g, '').split('')
}

/** What a screen reader says for the boxes: the digits one by one. */
export function codeLabel(code: string): string {
  return `Código ${codeBoxes(code).join(' ')}`
}

/** The server in "servidor: …", without the https:// every server has. */
export function serverLabel(server: string, defaultServer: string): string {
  const shown = server.trim() || defaultServer
  return shown.replace(/^https:\/\//, '').replace(/\/+$/, '')
}

/** The line under the code: the time left, or that the request expired. */
export function countdownText(expiresAt: string, now: number): string {
  const left = Math.max(0, Math.floor((Date.parse(expiresAt) - now) / 1000))
  if (left === 0) return 'O pedido expirou: peça um novo.'
  return `Esperando a confirmação · expira em ${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`
}

/**
 * What the sign-in screen tells someone a v1 install left a connection token for, which no
 * longer gets them in; nothing once they are signed in or already holding a signup link.
 */
export function v1Notice(state: Pick<State, 'logged_in' | 'saved_connection_token'>, invite: boolean): string | null {
  if (state.logged_in || invite || !state.saved_connection_token) return null
  return 'O Shade mudou: peça a quem te convidou um link para criar sua conta'
}
