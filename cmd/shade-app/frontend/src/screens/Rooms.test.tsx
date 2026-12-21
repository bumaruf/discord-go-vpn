// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { rooms, sampleApi } from '../../dev/samples'
import { api, type Room } from '../api'
import { App } from '../App'
import { shownToast, toast } from '../components/toast'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

const [valheim, cs, minecraft] = rooms
let root: Root
let list: Room[]
const copyText = vi.fn(async (_: string) => true)

beforeEach(() => {
  list = rooms
  copyText.mockClear()
  toast('nada ainda')
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

async function open(screen: object) {
  Object.assign(api, sampleApi, { reopenedScreen: async () => JSON.stringify(screen), rooms: async () => list, copyText })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
const click = (name: string) => act(() => actor.click(name))
const pick = (room: Room) =>
  act(async () => document.querySelector<HTMLElement>(`button[title="${room.name}"]`)!.click())
/** The server says the rooms changed, and now answers with these. */
const change = (next: Room[]) =>
  act(async () => {
    list = next
    actor.emit('rooms', null)
  })
const shown = () => document.querySelector('h1')?.textContent
const current = () => document.querySelector('nav [aria-current="true"]')?.firstChild?.textContent

it('shows the first room until another is picked, and keeps it over the other tabs', async () => {
  await open({ name: 'rooms' })
  expect(shown()).toBe(valheim.name)
  await pick(cs)
  expect(shown()).toBe(cs.name)
  expect(current()).toBe(cs.name)
  await click('Arquivos')
  await act(async () => [...document.querySelectorAll<HTMLElement>('header nav button')][1].click())
  expect(shown()).toBe(cs.name)
})

it('says so when the room on screen is gone and shows another', async () => {
  await open({ name: 'room', id: cs.id })
  await change([valheim, minecraft])
  expect(shown()).toBe(valheim.name)
  expect(shownToast()?.text).toBe(`Você não está mais em ${cs.name}`)
})

it('says so of a room nobody picked, and of the last one', async () => {
  await open({ name: 'rooms' })
  await change([])
  expect(shown()).toBe('Nenhuma sala ainda')
  expect(shownToast()?.text).toBe(`Você não está mais em ${valheim.name}`)
})

it('says nothing when another room is gone', async () => {
  await open({ name: 'room', id: cs.id })
  await change([valheim, cs])
  expect(shown()).toBe(cs.name)
  expect(shownToast()?.text).toBe('nada ainda')
})

it('says the person left, and not that the room is gone, when they leave it', async () => {
  await open({ name: 'room', id: valheim.id })
  api.leaveRoom = async () => {
    list = [cs, minecraft]
  }
  await click('Sair da sala')
  await act(async () => document.querySelector<HTMLElement>('[role="dialog"] [type="submit"]')!.click())
  expect(shown()).toBe(cs.name)
  expect(shownToast()?.text).toBe(`Você saiu de ${valheim.name}`)
})

it('copies my address, a member’s and the invitation, and confirms each', async () => {
  await open({ name: 'room', id: valheim.id })
  await click('Copiar IP')
  expect(copyText).toHaveBeenLastCalledWith('10.20.3.4')
  expect(shownToast()?.text).toBe('Seu IP copiado: 10.20.3.4')
  await click('Copiar o IP de Lia, 10.20.3.1')
  expect(copyText).toHaveBeenLastCalledWith('10.20.3.1')
  expect(shownToast()?.text).toBe('IP de Lia copiado: 10.20.3.1')
  await click('Convidar')
  expect(copyText).toHaveBeenLastCalledWith(expect.stringContaining('/s/K7Q4MX'))
  expect(shownToast()?.text).toMatch(/^Convite copiado/)
})

it('offers the invitation in the list to someone alone in the room', async () => {
  await open({ name: 'room', id: valheim.id })
  expect(document.body.textContent).not.toContain('Ninguém mais online agora')
  await pick(minecraft)
  await click('Copiar convite')
  expect(copyText).toHaveBeenLastCalledWith(expect.stringContaining('/s/H9P3ZD'))
})

it('closes the new room screen back on the room it covered', async () => {
  await open({ name: 'room', id: cs.id })
  await click('Entrar com código')
  expect(document.querySelector('[role="dialog"]')).not.toBeNull()
  await click('Cancelar')
  expect(document.querySelector('[role="dialog"]')).toBeNull()
  expect(shown()).toBe(cs.name)
})
