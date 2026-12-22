import { describe, expect, it } from 'vitest'
import provisiondRooms from '../../../../internal/provisiond/httpapi/rooms.go?raw'
import type { RoomPreview } from './api'
import { codeStatus, foreignLink, pastedCode } from './joinRoom'

const preview = (members: number, max_members: number): RoomPreview => ({
  name: 'CS de domingo',
  code: 'P2D9XA',
  owner_nickname: 'Téo',
  members,
  max_members,
})

describe('codeStatus', () => {
  it('says how to fill the code before there is one to look up', () => {
    expect(codeStatus(null)).toEqual({ kind: 'hint', text: 'Seis letras e números. Colar o link da sala também vale.' })
  })

  it('says it is looking', () => {
    expect(codeStatus('looking')).toEqual({ kind: 'looking', text: 'Procurando a sala…' })
  })

  it.each([
    [3, 5, 'de Téo · 3 de 5 · 2 vagas'],
    [4, 5, 'de Téo · 4 de 5 · 1 vaga'],
  ])('shows the room, its owner and its seats: %i of %i', (members, max, text) => {
    expect(codeStatus({ preview: preview(members, max) })).toEqual({ kind: 'found', name: 'CS de domingo', owner: 'Téo', text })
  })

  it('says a room at its limit is full, and what to do', () => {
    expect(codeStatus({ preview: preview(8, 8) })).toEqual({
      kind: 'full',
      name: 'CS de domingo',
      owner: 'Téo',
      text: 'de Téo · 8 de 8 · lotada: peça ao dono para aumentar o limite',
    })
  })

  it('says no room has this code, which it knows by provisiond’s text', () => {
    const error = 'sala não encontrada; confira o código'
    expect(provisiondRooms).toContain(`"${error}"`)
    expect(codeStatus({ error })).toEqual({
      kind: 'missing',
      text: 'Nenhuma sala com esse código. Confira com quem te mandou.',
    })
  })

  it('repeats any other error of the server', () => {
    expect(codeStatus({ error: 'muitas tentativas; espere um pouco' })).toEqual({ kind: 'error', text: 'Muitas tentativas; espere um pouco.' })
  })
})

describe('foreignLink', () => {
  const link = { kind: 'room', code: 'Q2W7RT', server: 'https://outro.exemplo.net' } as const

  it('is a room link from another server than the account’s', () => {
    expect(foreignLink(link, 'https://shade.exemplo.com')).toBe(true)
    expect(foreignLink(link, 'https://outro.exemplo.net')).toBe(false)
  })

  it('is not a code without a server', () => {
    expect(foreignLink({ kind: 'room', code: 'Q2W7RT' }, 'https://shade.exemplo.com')).toBe(false)
    expect(foreignLink(undefined, 'https://shade.exemplo.com')).toBe(false)
  })
})

describe('pastedCode', () => {
  it.each([
    ['k7q4mx', 'K7Q4MX'],
    ['K7Q-4MX', 'K7Q4MX'],
    [' k7q 4mx ', 'K7Q4MX'],
    ['K7Q-4MXA', 'K7Q4MX'],
    ['K7', 'K7'],
    // What the app copies on a server without public pages.
    ['Entra na minha sala "Rei-dos CS" no Shade com o código K7Q-4MX', 'K7Q4MX'],
  ])('reads %s', (typed, code) => {
    expect(pastedCode(typed)).toBe(code)
  })
})
