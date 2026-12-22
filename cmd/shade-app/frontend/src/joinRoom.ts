import type { Link, Room, RoomPreview } from './api'
import { cleanCode, sentence } from './format'

export const codeLength = 6

/** What asking the server about a code came to; null while there is no whole code to ask about. */
export type Lookup = 'looking' | { preview: RoomPreview } | { error: string } | null

export type CodeStatus =
  | { kind: 'hint' | 'looking' | 'missing' | 'error'; text: string }
  | { kind: 'found' | 'full' | 'mine'; name: string; owner: string; text: string }

// provisiond's text (roomFailed in internal/provisiond/httpapi/rooms.go). A 404 alone doesn't tell:
// it is also the answer of a server without rooms. In other words it still shows, as any error.
const unknownCode = 'sala não encontrada; confira o código'

/** What the window says under the code; mine is the room of it the person is already in. */
export function codeStatus(lookup: Lookup, mine?: Room): CodeStatus {
  if (mine) {
    const owner = mine.members.find((m) => m.owner)?.nickname ?? ''
    return { kind: 'mine', name: mine.name, owner, text: `de ${owner} · você já está nesta sala` }
  }
  if (lookup === null) return { kind: 'hint', text: 'Seis letras e números. Colar o link da sala também vale.' }
  if (lookup === 'looking') return { kind: 'looking', text: 'Procurando a sala…' }
  if ('error' in lookup) {
    if (lookup.error !== unknownCode) return { kind: 'error', text: sentence(lookup.error) }
    return { kind: 'missing', text: 'Nenhuma sala com esse código. Confira com quem te mandou.' }
  }
  const { name, owner_nickname: owner, members, max_members } = lookup.preview
  const free = max_members - members
  const full = free <= 0
  const seats = full ? 'lotada: peça ao dono para aumentar o limite' : `${free} ${free === 1 ? 'vaga' : 'vagas'}`
  return { kind: full ? 'full' : 'found', name, owner, text: `de ${owner} · ${members} de ${max_members} · ${seats}` }
}

/** Whether a link names a room this account's server doesn't have. Go spells both servers alike. */
export function foreignLink(link: Link | undefined, server: string): boolean {
  return Boolean(link?.server) && link?.server !== server
}

/** The code in what was typed or pasted: alone in any form, or at the end of the invitation's text. */
export function pastedCode(text: string): string {
  const inText = text.match(/\b[A-Z0-9]{3}-[A-Z0-9]{3}\b/gi)?.at(-1)
  return cleanCode(inText ?? text).slice(0, codeLength)
}
