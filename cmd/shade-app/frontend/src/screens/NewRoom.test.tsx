// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { room as sampleRoom, rooms, sampleApi, signedIn, signedOut } from '../../dev/samples'
import { api, type Link, type Room, type RoomPreview } from '../api'
import { App } from '../App'
import { shownToast, toast } from '../components/toast'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}

const lethal = sampleRoom('Quinta do Lethal', 'Q7L5NX', '10.20.1.0/24', rooms[0].members)
const preview: RoomPreview = { name: lethal.name, code: lethal.code, owner_nickname: 'Bia', members: 2, max_members: 8 }
const link: Link = { code: 'Q7L5NX', server: signedIn.server, server_host: 'shade.exemplo.com' }
const foreign: Link = { code: 'Q2W7RT', server: 'https://outro.exemplo.net', server_host: 'outro.exemplo.net' }

let root: Root

let list: Room[]
const enter = async () => {
  list = [...rooms, lethal]
  return lethal
}

beforeEach(() => {
  list = rooms
  toast('nada ainda')
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

async function open(more: Partial<typeof api>) {
  Object.assign(api, sampleApi, {
    rooms: async () => list,
    previewRoom: async () => preview,
    joinRoom: enter,
    ...more,
  })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
const at = (screen: object) => ({ reopenedScreen: async () => JSON.stringify(screen) })
const joining = at({ name: 'new', mode: 'join' })

const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
const title = () => dialog()?.querySelector('h2')?.textContent
const code = () => dialog()!.querySelector('input')!
const submit = () => dialog()!.querySelector<HTMLButtonElement>('[type="submit"]')!
const type = (text: string) => act(() => actor.fill('Código da sala', text))
const paste = (text: string) =>
  act(async () => {
    const e = new Event('paste', { bubbles: true, cancelable: true })
    code().dispatchEvent(Object.assign(e, { clipboardData: { getData: () => text } }))
  })
const click = (name: string) => act(() => actor.click(name))
const send = (event: string, data: unknown) => act(async () => actor.emit(event, data))
const barButton = (name: string) =>
  [...document.querySelectorAll<HTMLElement>('header button')].find((b) => b.textContent!.startsWith(name))!
/** A real click: the press comes first, and what it does may take the button away. */
const press = (el: HTMLElement) =>
  act(async () => {
    el.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
    el.click()
  })

it.each([
  ['create', 'Criar sala'],
  ['join', 'Entrar com código'],
])('reopens the old new-room screen on its window: %s', async (mode, name) => {
  await open(at({ name: 'new', mode }))
  expect(title()).toBe(name)
  expect(dialog()!.contains(document.activeElement)).toBe(true)
  expect(document.activeElement?.tagName).toBe('INPUT')
  expect(dialog()!.textContent).toContain('Quem está na sala recebe o IP da sua internet')
})

it('shows the room before joining it, and opens it after', async () => {
  await open(joining)
  expect(submit().disabled).toBe(true)
  await type('q7l5nx')
  expect(code().value).toBe('Q7L5NX')
  expect(dialog()!.textContent).toContain('de Bia · 2 de 8 · 6 vagas')
  await click('Entrar na sala')
  expect(dialog()).toBeNull()
  expect(document.querySelector('h1')!.textContent).toBe(lethal.name)
  expect(shownToast()?.text).toBe(`Você entrou em ${lethal.name}`)
})

it('doesn’t let into a full room', async () => {
  await open({ ...joining, previewRoom: async () => ({ ...preview, members: 8 }) })
  await type('q7l5nx')
  expect(dialog()!.textContent).toContain('Lotada')
  expect(submit().disabled).toBe(true)
})

it('opens a room the person is already in, even a full one, instead of joining it', async () => {
  const previewRoom = vi.fn(async () => ({ ...preview, members: 8 }))
  const joinRoom = vi.fn(enter)
  const mine: Link = { ...link, code: rooms[1].code }
  await open({ takeLink: async () => mine, previewRoom, joinRoom })
  expect(dialog()!.textContent).toContain('você já está nesta sala')
  expect(dialog()!.textContent).not.toContain('Lotada')
  await click('Abrir a sala')
  expect(dialog()).toBeNull()
  expect(document.querySelector('h1')!.textContent).toBe(rooms[1].name)
  expect([...document.querySelectorAll('nav[aria-label="Suas salas"] li')].map((li) => li.querySelector('button')!.firstChild!.textContent)).toEqual(
    rooms.map((r) => r.name),
  )
  expect(joinRoom).not.toHaveBeenCalled()
})

it('looks again for a room the server failed to answer about', async () => {
  let asked = 0
  await open({
    ...joining,
    previewRoom: async () => (asked++ === 0 ? Promise.reject(new Error('o servidor não respondeu')) : preview),
  })
  await type('q7l5nx')
  expect(dialog()!.textContent).toContain('O servidor não respondeu.')
  await click('Tentar de novo')
  expect(dialog()!.textContent).toContain(lethal.name)
  expect(document.activeElement).toBe(code())
})

it('forgets the answer about a code that changed meanwhile', async () => {
  let answer = (_: RoomPreview) => {}
  await open({ ...joining, previewRoom: () => new Promise((resolve) => (answer = resolve)) })
  await type('q7l5nx')
  await type('q7l5n')
  await act(async () => answer(preview))
  expect(dialog()!.textContent).not.toContain(lethal.name)
})

it('keeps the room in sight when joining it fails', async () => {
  await open({ ...joining, joinRoom: () => Promise.reject(new Error('a sala está cheia')) })
  await type('q7l5nx')
  await click('Entrar na sala')
  expect(dialog()!.querySelector('[role="alert"]')!.textContent).toBe('A sala está cheia.')
  expect(dialog()!.textContent).toContain(lethal.name)
  expect(submit().disabled).toBe(false)
})

it('opens filled in by a link', async () => {
  await open({ takeLink: async () => link })
  expect(title()).toBe('Entrar com código')
  expect(code().value).toBe('Q7L5NX')
  expect(dialog()!.textContent).toContain(lethal.name)
})

it('takes a pasted link, and the same one again', async () => {
  // As the Go side does: the link comes back as an event.
  await open({
    ...joining,
    openLink: async (text) => {
      if (!text.includes('/s/')) return false
      actor.emit('link', { ...link })
      return true
    },
  })
  const field = code()
  await type('https://shade.exemplo.com/s/Q7L5NX')
  expect(code().value).toBe('Q7L5NX')
  await type('q7')
  await type('Entra na minha sala "Quinta do Lethal" no Shade: https://shade.exemplo.com/s/Q7L5NX')
  expect(code()).toBe(field)
  expect(code().value).toBe('Q7L5NX')
  await type('https://exemplo.com')
  expect(dialog()!.textContent).toContain('Esse link não é de uma sala')
})

it('takes what is pasted over a code already there', async () => {
  const openLink = vi.fn(async () => true)
  await open({ ...joining, openLink })
  await type('k7q4mx')
  await paste('Entra na minha sala "Quinta do Lethal" no Shade com o código Q7L-5NX')
  expect(code().value).toBe('Q7L5NX')
  await paste('https://shade.exemplo.com/s/K7Q4MX')
  expect(openLink).toHaveBeenCalledWith('https://shade.exemplo.com/s/K7Q4MX')
})

it('leaves the window on a link that arrived while joining another room', async () => {
  let joined = (_: Room) => {}
  await open({ takeLink: async () => link, joinRoom: () => new Promise((resolve) => (joined = resolve)) })
  await click('Entrar na sala')
  expect(code().readOnly).toBe(true)
  await send('link', { ...link, code: 'K7Q4MX' })
  await act(async () => joined(lethal))
  expect(code().value).toBe('K7Q4MX')
  expect(submit().disabled).toBe(false)
})

it('keeps a link opened before signing in for after', async () => {
  let state = signedOut
  await open({ state: async () => state, takeLink: async () => link })
  expect(dialog()).toBeNull()
  state = signedIn
  await send('state', state)
  expect(code().value).toBe('Q7L5NX')
})

it('explains a link from another server and offers to sign out, onto that server’s sign-in', async () => {
  const logout = vi.fn(async () => actor.emit('state', signedOut))
  await open({ ...at({ name: 'rooms' }), logout })
  await send('link', foreign)
  expect(title()).toBe('Link de outro servidor')
  expect(dialog()!.textContent).toContain('Q2W-7RT')
  expect(dialog()!.textContent).toContain(
    'Esse link é de uma sala em outro.exemplo.net, e sua conta é de shade.exemplo.com.',
  )
  await click('Sair da conta')
  expect(logout).toHaveBeenCalled()
  await click('Confio, continuar')
  expect(document.body.textContent).toContain('servidor: outro.exemplo.net')
  await send('state', { ...signedIn, server: foreign.server, server_host: foreign.server_host })
  expect(title()).toBe('Entrar com código')
  expect(code().value).toBe('Q2W7RT')
})

it('forgets the other server once its window is closed', async () => {
  await open(at({ name: 'rooms' }))
  await send('link', foreign)
  await click('Fechar')
  await send('state', signedOut)
  expect(document.body.textContent).toContain('servidor: shade.exemplo.com')
})

it('gives the focus back to what opened it, even after a pasted link changed the window', async () => {
  await open(at({ name: 'rooms' }))
  await click('Entrar com código')
  await send('link', foreign)
  expect(title()).toBe('Link de outro servidor')
  await click('Fechar')
  expect(document.activeElement?.textContent).toBe('Entrar com código')
})

it('goes to the tab clicked behind the window', async () => {
  await open(joining)
  await press(barButton('Arquivos'))
  expect(dialog()).toBeNull()
  expect(barButton('Arquivos').getAttribute('aria-current')).toBe('page')
})

it('closes on its own tab, leaving the rooms', async () => {
  await open(joining)
  await press(barButton('Salas'))
  expect(dialog()).toBeNull()
  expect(barButton('Salas').getAttribute('aria-current')).toBe('page')
})

it('copies the invitation of the room it created', async () => {
  const copyText = vi.fn(async (_: string) => true)
  await open({ ...at({ name: 'new', mode: 'create' }), createRoom: enter, copyText })
  await act(() => actor.fill('Nome da sala', lethal.name))
  await click('Criar e copiar convite')
  expect(copyText).toHaveBeenCalledWith('Entra na minha sala "Quinta do Lethal" no Shade: https://shade.exemplo.com/s/Q7L5NX')
})

it('stays where the person went while the room was being created', async () => {
  let created = (_: typeof lethal) => {}
  await open({ ...at({ name: 'new', mode: 'create' }), createRoom: () => new Promise((resolve) => (created = resolve)) })
  await act(() => actor.fill('Nome da sala', lethal.name))
  await click('Criar e copiar convite')
  await press(barButton('Arquivos'))
  await act(async () => created(lethal))
  expect(barButton('Arquivos').getAttribute('aria-current')).toBe('page')
  expect(shownToast()?.text).toBe('Sala criada, convite copiado')
})

it('opens the room even when its invitation could not be copied', async () => {
  await open({
    ...at({ name: 'new', mode: 'create' }),
    createRoom: enter,
    copyText: () => Promise.reject(new Error('sem área de transferência')),
  })
  await act(() => actor.fill('Nome da sala', lethal.name))
  await click('Criar e copiar convite')
  expect(document.querySelector('h1')!.textContent).toBe(lethal.name)
  expect(shownToast()?.text).toBe('Sala criada')
})

it('says why a room could not be created and keeps what was typed', async () => {
  const reason = 'você já é dono do máximo de salas; apague uma para criar outra'
  await open({ ...at({ name: 'new', mode: 'create' }), createRoom: () => Promise.reject(new Error(reason)) })
  await act(() => actor.fill('Nome da sala', lethal.name))
  await click('Criar e copiar convite')
  expect(dialog()!.querySelector('[role="alert"]')!.textContent).toBe('Você já é dono do máximo de salas; apague uma para criar outra.')
  expect(dialog()!.querySelector('input')!.value).toBe(lethal.name)
})

it('opens over another window, and Esc closes only the one on top', async () => {
  await open(at({ name: 'room', id: rooms[1].id }))
  await click('Gerenciar a sala')
  await send('link', link)
  const esc = () =>
    act(async () => {
      document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    })
  expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(2)
  await esc()
  expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1)
  expect(title()).toMatch(/^Gerenciar/)
  await esc()
  expect(dialog()).toBeNull()
})

it('keeps the keyboard when the window under it goes away', async () => {
  await open(at({ name: 'room', id: rooms[1].id }))
  await click('Gerenciar a sala')
  await send('link', link)
  // Someone else owns the room now, which closes the drawer.
  list = rooms.map((r) => (r === rooms[1] ? { ...r, owner_id: 'duda' } : r))
  await send('rooms', null)
  expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1)
  expect(document.activeElement).toBe(code())
})
