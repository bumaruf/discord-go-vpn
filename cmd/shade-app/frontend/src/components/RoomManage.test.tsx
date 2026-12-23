// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { rooms, sampleApi, signedIn } from '../../dev/samples'
import { api, type Room } from '../api'
import { App } from '../App'
import { shownToast, toast } from './toast'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}
// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}

const [valheim, mine] = rooms
let root: Root
/** What the server lists; the calls below change it as the server would. */
let list: Room[]

function change(more: Partial<Room>): Room {
  const next = { ...list.find((r) => r.id === mine.id)!, ...more }
  list = list.map((r) => (r.id === mine.id ? next : r))
  return next
}
const updateRoom = vi.fn<typeof api.updateRoom>()
const kickMember = vi.fn<typeof api.kickMember>()
const transferRoom = vi.fn<typeof api.transferRoom>()
const rotateCode = vi.fn<typeof api.rotateCode>()

beforeEach(() => {
  list = rooms
  toast('nada ainda')
  updateRoom.mockReset().mockImplementation(async (_, name, max) =>
    change({ ...(name && { name }), ...(max && { max_members: max }) }),
  )
  kickMember.mockReset().mockImplementation(async (_, id) =>
    change({ members: mine.members.filter((m) => m.account_id !== id) }),
  )
  transferRoom.mockReset().mockImplementation(async (_, id) => change({ owner_id: id }))
  rotateCode.mockReset().mockImplementation(async () => change({ code: 'W5J8QZ' }))
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

async function open(room: Room) {
  Object.assign(api, sampleApi, {
    state: async () => signedIn,
    reopenedScreen: async () => JSON.stringify({ name: 'room', id: room.id }),
    rooms: async () => list,
    updateRoom,
    kickMember,
    transferRoom,
    rotateCode,
  })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
async function manage() {
  await open(mine)
  await click('Gerenciar a sala')
}
const click = (name: string) => act(() => actor.click(name))
const button = (name: string) =>
  [...document.querySelectorAll('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent) === name)
const drawer = () => document.querySelector('[role="dialog"]')
const limit = () => document.querySelector('[role="radio"][aria-checked="true"]')?.textContent
const errors = () => [...document.querySelectorAll('[role="alert"]')].map((e) => e.textContent).filter(Boolean)
const refuse = (message: string) => async () => {
  throw new Error(message)
}

it('lets the owner manage and delete the room, not leave it', async () => {
  await open(mine)
  expect(button('Sair da sala')).toBeUndefined()
  await click('Gerenciar a sala')
  expect(button('Apagar sala')).toBeDefined()
  expect(button('Tirar Rafa da sala')).toBeUndefined()
})

it('lets a member who is not the owner only leave it', async () => {
  await open(valheim)
  expect(button('Gerenciar a sala')).toBeUndefined()
  expect(button('Sair da sala')).toBeDefined()
})

it('saves the name alone, by its button', async () => {
  await manage()
  expect(button('Salvar')!.disabled).toBe(true)
  await act(() => actor.fill('Nome', '  CS de sábado '))
  await click('Salvar')
  expect(updateRoom.mock.calls).toEqual([[mine.id, 'CS de sábado', 0]])
  expect(drawer()!.querySelector('h2')!.textContent).toBe('Gerenciar CS de sábado')
  expect(shownToast()?.text).toBe('Nome salvo')
  expect(button('Salvar')!.disabled).toBe(true)
})

it('saves the limit alone, as it is chosen', async () => {
  await manage()
  await act(() => actor.fill('Nome', 'não salvo'))
  await click('16')
  expect(updateRoom.mock.calls).toEqual([[mine.id, '', 16]])
  expect(limit()).toBe('16')
  expect(shownToast()?.text).toBe('Limite: até 16 pessoas')
  expect(button('2')!.disabled).toBe(true)
})

it('saves limits chosen in a row one at a time, so the last one stays', async () => {
  await manage()
  const answers: (() => void)[] = []
  updateRoom.mockImplementation((_, __, max) => new Promise((done) => answers.push(() => done(change({ max_members: max })))))
  await click('16')
  await click('32')
  expect(updateRoom).toHaveBeenCalledTimes(1)
  await act(async () => answers[0]())
  expect(updateRoom).toHaveBeenCalledTimes(2)
  await act(async () => answers[1]())
  expect(limit()).toBe('32')
})

it('goes back to the saved limit when the server refuses another', async () => {
  await manage()
  updateRoom.mockImplementation(refuse('o limite precisa ser de 2 a 253 pessoas'))
  await click('5')
  expect(limit()).toBe('8')
  expect(button('5')!.closest('.flex-col')!.parentElement!.textContent).toContain('O limite precisa')
  expect(errors()).toEqual(['O limite precisa ser de 2 a 253 pessoas.'])
})

it('shows the new code', async () => {
  await manage()
  await click('Trocar o código')
  expect(drawer()!.textContent).toContain('W5J-8QZ')
  expect(shownToast()?.text).toBe('Código trocado. O antigo não funciona mais.')
})

const lateList = () => new Promise<Room[]>(() => {})
const code = () => drawer()!.querySelector('[aria-live]')!.textContent

it.each<[string, () => Promise<Room[]>]>([
  ['is late', lateList],
  ['fails', refuse('o servidor não respondeu')],
])('shows and invites with each new code while the list %s', async (_, rooms) => {
  await manage()
  api.rooms = rooms
  await click('Trocar o código')
  expect(code()).toBe('W5J-8QZ')
  rotateCode.mockImplementation(async () => change({ code: 'H2P9TX' }))
  await click('Trocar o código')
  expect(code()).toBe('H2P-9TX')

  rotateCode.mockImplementation(refuse('o servidor não respondeu'))
  await click('Trocar o código')
  expect(code()).toBe('H2P-9TX')
  expect(errors()).toContain('O servidor não respondeu.')

  const copyText = vi.fn(async (_: string) => true)
  api.copyText = copyText
  await click('Fechar')
  await click('Convidar')
  expect(copyText.mock.lastCall![0]).toContain('H2P9TX')
})

it('does not go back to the code of a list asked before the change', async () => {
  await manage()
  const before = list
  let answer = () => {}
  api.rooms = () => new Promise((done) => (answer = () => done(before)))
  await act(async () => actor.emit('rooms', null))
  const answerOld = answer
  await click('Trocar o código')
  await act(async () => answerOld())
  expect(code()).toBe('W5J-8QZ')
})

it('goes through no other limit when one is chosen again', async () => {
  await manage()
  const answers: (() => void)[] = []
  updateRoom.mockImplementation((_, __, max) => new Promise((done) => answers.push(() => done(change({ max_members: max })))))
  for (const name of ['16', '32', '16']) await click(name)
  for (const i of [0, 1, 2]) {
    await act(async () => answers[i]())
    expect(limit()).toBe('16')
  }
})

it('waits for a change still on its way when the drawer opens again', async () => {
  await manage()
  let answer = () => {}
  rotateCode.mockImplementationOnce(() => new Promise((done) => (answer = () => done(change({ code: 'W5J8QZ' })))))
  await click('Trocar o código')
  await click('Fechar')
  await click('Gerenciar a sala')
  rotateCode.mockImplementation(async () => change({ code: 'H2P9TX' }))
  await click('Trocar o código')
  expect(rotateCode).toHaveBeenCalledTimes(1)
  await act(async () => answer())
  expect(rotateCode).toHaveBeenCalledTimes(2)
  expect(code()).toBe('H2P-9TX')
})

it('does not bring back a room gone while a change was on its way', async () => {
  await manage()
  let answer = () => {}
  rotateCode.mockImplementation(() => new Promise((done) => (answer = () => done({ ...mine, code: 'W5J8QZ' }))))
  await click('Trocar o código')
  list = [valheim]
  await act(async () => actor.emit('rooms', null))
  api.rooms = lateList
  await act(async () => answer())
  expect(document.querySelector('nav[aria-label="Suas salas"]')!.textContent).not.toContain(mine.name)
})

it('shows the name, the limit, who left and the new owner while the list is late', async () => {
  await manage()
  api.rooms = lateList
  await act(() => actor.fill('Nome', 'CS de sábado'))
  await click('Salvar')
  expect(drawer()!.querySelector('h2')!.textContent).toBe('Gerenciar CS de sábado')
  await click('16')
  expect(limit()).toBe('16')
  await click('Tirar Duda da sala')
  await click('Tirar')
  expect(button('Tirar Duda da sala')).toBeUndefined()
  await click('Passar a sala para Bia')
  await click('Passar')
  expect(button('Sair da sala')).toBeDefined()
  expect(button('Gerenciar a sala')).toBeUndefined()
})

it('takes someone out only after asking in their row, and stays open', async () => {
  await manage()
  await click('Tirar Duda da sala')
  expect(errors()).toEqual(['Tirar Duda da sala? O código muda, e os convites antigos param de funcionar.'])
  expect(document.activeElement).toBe(button('Cancelar'))
  await click('Cancelar')
  expect(kickMember).not.toHaveBeenCalled()
  expect(document.activeElement).toBe(button('Tirar Duda da sala'))

  await click('Tirar Duda da sala')
  await click('Tirar')
  expect(kickMember.mock.calls).toEqual([[mine.id, 'duda']])
  expect(button('Tirar Duda da sala')).toBeUndefined()
  expect(drawer()).not.toBeNull()
  expect(shownToast()?.text).toBe('Duda saiu da sala, e o código agora é outro')
})

it('does not take a double click on what asks as the answer', async () => {
  await manage()
  await click('Tirar Duda da sala')
  await act(async () => button('Tirar')!.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 2 })))
  expect(kickMember).not.toHaveBeenCalled()
  expect(errors()).toEqual(['Tirar Duda da sala? O código muda, e os convites antigos param de funcionar.'])
  await act(async () => button('Cancelar')!.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 2 })))
  expect(errors()).toEqual(['Tirar Duda da sala? O código muda, e os convites antigos param de funcionar.'])
})

it('asks one thing at a time', async () => {
  await manage()
  await click('Tirar Duda da sala')
  await click('Passar a sala para Bia')
  expect(errors()).toEqual(['Passar a sala para Bia? Você deixa de ser o dono.'])
  await click('Apagar sala')
  expect(errors()).toHaveLength(1)
  expect(button('Passar a sala para Bia')).toBeDefined()
})

it('closes once the room is someone else’s, who may give it back without it opening again', async () => {
  await manage()
  await click('Passar a sala para Duda')
  await click('Passar')
  expect(transferRoom.mock.calls).toEqual([[mine.id, 'duda']])
  expect(drawer()).toBeNull()
  expect(button('Sair da sala')).toBeDefined()
  expect(shownToast()?.text).toBe(`${mine.name} agora é de Duda`)

  change({ owner_id: 'rafa' })
  await act(async () => actor.emit('rooms', null))
  expect(button('Gerenciar a sala')).toBeDefined()
  expect(drawer()).toBeNull()
})

it('says beside the action what the server refused, and stays open', async () => {
  await manage()
  transferRoom.mockImplementation(refuse('essa pessoa não está na sala'))
  await click('Passar a sala para Duda')
  await click('Passar')
  const row = [...drawer()!.querySelectorAll('li')].find((li) => li.textContent!.includes('Essa pessoa não está na sala.'))
  expect(row?.textContent).toContain('Passar a sala para Duda?')

  api.deleteRoom = refuse('o servidor não respondeu')
  await click('Apagar sala')
  expect(errors()).not.toContain('Essa pessoa não está na sala.')
  await click('Apagar sala')
  expect(errors()).toContain('O servidor não respondeu.')
  expect(drawer()!.querySelector('h2')!.textContent).toBe(`Gerenciar ${mine.name}`)
})

it('sends a double click once', async () => {
  await manage()
  rotateCode.mockImplementation(() => new Promise(() => {}))
  await click('Trocar o código')
  await click('Trocar o código')
  expect(rotateCode).toHaveBeenCalledTimes(1)
})

it('keeps the question open when leaving fails', async () => {
  await open(valheim)
  api.leaveRoom = refuse('o servidor não respondeu')
  await click('Sair da sala')
  await act(async () => document.querySelector<HTMLElement>('[role="dialog"] [type="submit"]')!.click())
  expect(drawer()!.textContent).toContain('O servidor não respondeu.')
})

it('offers a limit that is none of the ready-made ones', async () => {
  list = rooms.map((r) => (r.id === mine.id ? { ...r, max_members: 12 } : r))
  await manage()
  expect(limit()).toBe('12')
})

it('waits for the limit before giving the room away, which would undo each other', async () => {
  await manage()
  let answer = () => {}
  updateRoom.mockImplementation((_, __, max) => new Promise((done) => (answer = () => done(change({ max_members: max })))))
  await click('16')
  await click('Passar a sala para Duda')
  await click('Passar')
  expect(transferRoom).not.toHaveBeenCalled()
  await act(async () => answer())
  expect(transferRoom).toHaveBeenCalledTimes(1)
  expect(drawer()).toBeNull()
})

it('keeps the question until its answer comes back', async () => {
  await manage()
  let fail = (_: Error) => {}
  kickMember.mockImplementation(() => new Promise((_, reject) => (fail = reject)))
  await click('Tirar Duda da sala')
  await click('Tirar')
  for (const name of ['Cancelar', 'Apagar sala', 'Trocar o código', 'Tirar Bia da sala'])
    expect(button(name)!.disabled).toBe(true)
  await click('16')
  expect(updateRoom).not.toHaveBeenCalled()

  await act(async () => fail(new Error('o servidor não respondeu')))
  expect(errors()).toEqual(['Tirar Duda da sala? O código muda, e os convites antigos param de funcionar.', 'O servidor não respondeu.'])
  expect(button('Cancelar')!.disabled).toBe(false)
})

it('keeps what was typed while the name was being saved', async () => {
  await manage()
  let answer = () => {}
  updateRoom.mockImplementation((_, name) => new Promise((done) => (answer = () => done(change({ name })))))
  await act(() => actor.fill('Nome', 'CS'))
  await click('Salvar')
  await act(() => actor.fill('Nome', 'CS de sábado'))
  await act(async () => answer())
  expect(document.querySelector('input')!.value).toBe('CS de sábado')
})

it('gives the focus back to Apagar sala when deleting is cancelled', async () => {
  await manage()
  await click('Apagar sala')
  await click('Cancelar')
  expect(document.activeElement).toBe(button('Apagar sala'))
  expect(errors()).toEqual([])
})

it.each(['Passar a sala para Duda', 'Tirar Duda da sala'])('gives the focus back when the question is cancelled: %s', async (name) => {
  await manage()
  await click(name)
  await click('Cancelar')
  expect(document.activeElement).toBe(button(name))
})

it('says under the name and the code why each was refused', async () => {
  await manage()
  updateRoom.mockImplementation(refuse('nome recusado'))
  rotateCode.mockImplementation(refuse('código recusado'))
  await act(() => actor.fill('Nome', 'CS'))
  await click('Salvar')
  expect(document.querySelector('form [role="alert"]')!.textContent).toBe('Nome recusado.')
  await click('Trocar o código')
  expect(errors()).toEqual(['Código recusado.'])
  expect(button('Trocar o código')!.parentElement!.parentElement!.textContent).toContain('Código recusado.')
})
