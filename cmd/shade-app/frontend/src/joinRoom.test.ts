import { describe, expect, it } from 'vitest'
import provisiondRooms from '../../../../internal/provisiond/httpapi/rooms.go?raw'
import roomsPackage from '../../../../internal/provisiond/rooms/rooms.go?raw'
import type { RoomPreview } from './api'
import { codeAlphabet, codeChar, codeStatus, foreignLink, pastedCode } from './joinRoom'

const preview = (members: number, max_members: number): RoomPreview => ({
  name: 'CS de domingo',
  code: 'P2D9XA',
  owner_nickname: 'Téo',
  members,
  max_members,
})

describe('codeStatus', () => {
  it('says nothing before there is a whole code to look up', () => {
    expect(codeStatus(null)).toEqual({ kind: 'empty' })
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
      text: 'Lotada, 8 de 8: peça mais vagas ao dono, Téo',
    })
  })

  it('says no room has this code, which it knows by provisiond’s text', () => {
    const error = 'sala não encontrada; confira o código'
    expect(provisiondRooms).toContain(`"${error}"`)
    expect(codeStatus({ error })).toEqual({
      kind: 'missing',
      text: 'Nenhuma sala com esse código. Confira se é o mais novo com quem te mandou.',
    })
  })

  it('repeats any other error of the server', () => {
    expect(codeStatus({ error: 'muitas tentativas; espere um pouco' })).toEqual({ kind: 'error', text: 'Muitas tentativas; espere um pouco.' })
  })
})

describe('foreignLink', () => {
  const link = { code: 'Q2W7RT', server: 'https://outro.exemplo.net', server_host: 'outro.exemplo.net' }

  it('is a room link from another server than the account’s', () => {
    expect(foreignLink(link, 'https://shade.exemplo.com')).toBe(true)
    expect(foreignLink(link, 'https://outro.exemplo.net')).toBe(false)
  })

  it('is not a code typed without a link', () => {
    expect(foreignLink(undefined, 'https://shade.exemplo.com')).toBe(false)
  })
})

describe('pastedCode', () => {
  it.each([
    ['k7q4mx', 'K7Q4MX'],
    ['K7Q-4MX', 'K7Q4MX'],
    [' k7q 4mx ', 'K7Q4MX'],
    ['o código é K7Q4MX, entra lá', 'K7Q4MX'],
    ['o código é KQXMPR', 'KQXMPR'],
    ['K7Q4MXA', ''],
    ['K7Q-0MX', ''],
    ['entra na minha sala', ''],
    ['K7', 'K7'],
    // What the app copies on a server without public pages.
    ['Entra na minha sala "Rei-dos CS" no Shade com o código K7Q-4MX', 'K7Q4MX'],
  ])('reads %s', (typed, code) => {
    expect(pastedCode(typed)).toBe(code)
  })
})

describe('codeChar', () => {
  it('knows provisiond’s alphabet', () => {
    expect(roomsPackage).toContain(`"${codeAlphabet}"`)
  })

  it.each([
    ['k', 'K'],
    ['7', '7'],
    ['1', 'L'],
    ['i', 'L'],
    ['0', ''],
    ['o', ''],
    ['-', ''],
    ['ç', ''],
  ])('takes %s as "%s"', (typed, char) => {
    expect(codeChar(typed)).toBe(char)
  })
})
