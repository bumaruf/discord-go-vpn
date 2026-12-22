import type { Link, Room, RoomPreview } from './api'
import { isWhole } from './codeInput'
import { cleanCode, sentence } from './format'

export const roomCodeLength = 6

/** What asking the server about a code came to; null while there is no whole code to ask about. */
export type Lookup = 'looking' | { preview: RoomPreview } | { error: string } | null

export type CodeStatus =
  | { kind: 'empty' }
  | { kind: 'looking' | 'missing' | 'error'; text: string }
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
  if (lookup === null) return { kind: 'empty' }
  if (lookup === 'looking') return { kind: 'looking', text: 'Procurando a sala…' }
  if ('error' in lookup) {
    if (lookup.error !== unknownCode) return { kind: 'error', text: sentence(lookup.error) }
    return { kind: 'missing', text: 'Nenhuma sala com esse código. Confira se é o mais novo com quem te mandou.' }
  }
  const { name, owner_nickname: owner, members, max_members } = lookup.preview
  const free = max_members - members
  const full = free <= 0
  // What to do comes first: a long nickname at the end may be cut.
  const text = full
    ? `Lotada, ${members} de ${max_members}: peça mais vagas ao dono, ${owner}`
    : `de ${owner} · ${members} de ${max_members} · ${free} ${free === 1 ? 'vaga' : 'vagas'}`
  return { kind: full ? 'full' : 'found', name, owner, text }
}

/** Whether a link names a room this account's server doesn't have. Go spells both servers alike. */
export function foreignLink(link: Link | undefined, server: string): boolean {
  return link !== undefined && link.server !== server
}

// provisiond's codeAlphabet (internal/provisiond/rooms/rooms.go).
export const codeAlphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'

/**
 * The room code's character a typed one stands for, or empty. No code has 1 or I, so they can only
 * be an L; 0 and O could be a D or a Q, so they stand for nothing.
 */
export function codeChar(typed: string): string {
  const char = typed.toUpperCase().replace(/[1I]/, 'L')
  return char.length === 1 && codeAlphabet.includes(char) ? char : ''
}

/** The code in pasted text: alone in any form, or inside the invitation; empty when there is none. */
export function pastedCode(text: string): string {
  const dashed = text.match(/\b[A-Z0-9]{3}-[A-Z0-9]{3}\b/gi)?.at(-1)
  // Without the dash, a word of six letters looks the same: a digit or the capitals tell it is a code.
  const joined = text.match(/\b(?=[A-Z]*[0-9])[A-Z0-9]{6}\b/gi)?.at(-1) ?? text.match(/\b[A-Z]{6}\b/g)?.at(-1)
  const alone = cleanCode(text)
  const found = cleanCode(dashed ?? joined ?? (alone.length <= roomCodeLength ? alone : ''))
  const code = [...found].map(codeChar).join('')
  // A character no code has would leave the ones after it in the wrong boxes.
  return code.length === found.length ? code : ''
}

/** Whether every box of a room code has its character. */
export const wholeCode = (slots: string) => isWhole(slots, roomCodeLength)
