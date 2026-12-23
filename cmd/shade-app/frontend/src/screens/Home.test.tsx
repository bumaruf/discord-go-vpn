// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { discordOff, discordOn, rooms, roomsUp, sampleApi, signedIn } from '../../dev/samples'
import { api, type Room, type State } from '../api'
import { App } from '../App'
import { shownToast } from '../components/toast'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}

const [valheim, cs, minecraft] = rooms
const discordConnect = vi.fn(async () => {})
const discordDisconnect = vi.fn(async () => {})
const switchRoom = vi.fn(async (_id: string, _on: boolean) => {})
let root: Root
let state: State

beforeEach(() => {
  for (const mock of [discordConnect, discordDisconnect, switchRoom]) mock.mockReset().mockResolvedValue()
})
afterEach(() => {
  vi.useRealTimers()
  act(() => root.unmount())
  document.body.replaceChildren()
})

async function open(more: Partial<State> = {}, list: () => Promise<Room[]> = async () => rooms) {
  state = { ...signedIn, ...more }
  Object.assign(api, sampleApi, { state: async () => state, rooms: list, discordConnect, discordDisconnect, switchRoom })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
const now = (more: Partial<State>) => act(async () => actor.emit('state', (state = { ...state, ...more })))
const click = (name: string) => act(() => actor.click(name))

const title = () => document.querySelector('h1')!.textContent
const card = () => document.querySelector('[aria-labelledby="discord-title"]')!
const tunnelSwitch = () => card().querySelector<HTMLButtonElement>('[role="switch"]')!
const flipTunnel = () => act(async () => tunnelSwitch().click())
const rows = () => [...document.querySelectorAll('[aria-labelledby="home-rooms"] li')]
const row = (room: Room) => rows().find((li) => li.textContent!.includes(room.name))!
const roomSwitch = (room: Room) => row(room).querySelector<HTMLButtonElement>('[role="switch"]')!
const button = (name: string) => [...document.querySelectorAll('button')].find((b) => b.textContent === name)

const starting = { ...discordOff, phase: 'starting', label: 'subindo' } as const

it('turns the tunnel on, at once in the switch and in the title', async () => {
  await open({ discord: discordOff })
  expect(tunnelSwitch().getAttribute('aria-checked')).toBe('false')
  await flipTunnel()
  expect(discordConnect).toHaveBeenCalledOnce()
  expect(tunnelSwitch().getAttribute('aria-checked')).toBe('true')
  expect(title()).toMatch(/^Conectando o Discord…/)
  expect(document.getElementById(tunnelSwitch().getAttribute('aria-describedby')!)!.textContent).toMatch(/^Conectando…/)
  await now({ discord: starting })
  await now({ discord: discordOn })
  expect(title()).toMatch(/^Discord no túnel/)
  expect(card().textContent).toContain('38 ms')
})

it('turns the tunnel off at once, and stays so while it goes down', async () => {
  await open()
  await flipTunnel()
  expect(discordDisconnect).toHaveBeenCalledOnce()
  expect(tunnelSwitch().getAttribute('aria-checked')).toBe('false')
  await now({ discord: { ...discordOn, rtt_ms: 40 } })
  expect(tunnelSwitch().getAttribute('aria-checked')).toBe('false')
  await now({ discord: discordOff })
  expect(card().textContent).toContain('Desligado. O Discord está na rede normal.')
})

it('says why the tunnel did not turn on, and tries again', async () => {
  await open({ discord: { ...discordOff, error: 'o servidor não respondeu' } })
  expect(card().querySelector('[role="alert"]')!.textContent).toBe('Não ligou: o servidor não respondeu.')
  await click('Tentar de novo')
  expect(discordConnect).toHaveBeenCalledOnce()
  expect(button('Tentar de novo')).toBeUndefined()
  expect(document.activeElement).toBe(tunnelSwitch())
})

it('shows why the click never reached the service', async () => {
  await open({ discord: discordOff })
  discordConnect.mockRejectedValue(new Error('o serviço do Shade não está rodando'))
  await flipTunnel()
  expect(card().querySelector('[role="alert"]')!.textContent).toBe('Não ligou: o serviço do Shade não está rodando.')
})

it('shows why a start failed even when it failed before the window saw it begin', async () => {
  vi.useFakeTimers()
  await open({ discord: discordOff })
  await flipTunnel()
  await now({ discord: { ...discordOff, error: 'o servidor não respondeu' } })
  await act(async () => vi.advanceTimersByTime(5000))
  expect(card().querySelector('[role="alert"]')!.textContent).toBe('Não ligou: o servidor não respondeu.')
})

it('turns each room on and off on its own, connecting until its address is there', async () => {
  await open({ rooms_off: [minecraft.id] })
  expect(rows().map((li) => li.querySelector('[role="switch"]')!.getAttribute('aria-checked'))).toEqual(['true', 'true', 'false'])
  await act(async () => roomSwitch(minecraft).click())
  expect(switchRoom).toHaveBeenLastCalledWith(minecraft.id, true)
  await now({ rooms_off: [] })
  expect(row(minecraft).textContent).toContain('Conectando…')
  const words = document.getElementById(roomSwitch(minecraft).getAttribute('aria-describedby')!)!
  expect([words.textContent, words.getAttribute('aria-live')]).toEqual(['Conectando…', 'polite'])
  await now({ network: { ...roomsUp, addresses: [...roomsUp.addresses!, '10.20.12.3/24'] } })
  expect(row(minecraft).textContent).toContain('Conectada')
  expect(row(minecraft).textContent).toContain('10.20.12.3')
  expect(title()).toBe('Discord no túnel · 3 salas ligadas')
  await act(async () => roomSwitch(valheim).click())
  expect(switchRoom).toHaveBeenLastCalledWith(valheim.id, false)
})

it('says in the room itself why its switch did not work', async () => {
  await open()
  switchRoom.mockRejectedValueOnce(new Error('não deu para salvar a escolha'))
  await act(async () => roomSwitch(cs).click())
  expect(row(cs).querySelector('[role="alert"]')!.textContent).toBe('Não deu para salvar a escolha.')
  expect(document.querySelectorAll('[role="alert"]')).toHaveLength(1)
  await act(async () => roomSwitch(cs).click())
  expect(document.querySelector('[role="alert"]')).toBeNull()
})

it('keeps the rooms in the order the server sends, whoever is online', async () => {
  const list = [minecraft, valheim, cs]
  await open({ rooms_off: [minecraft.id, valheim.id] }, async () => list)
  const names = () => rows().map((li) => li.querySelector('button')!.textContent)
  expect(names()).toEqual(list.map((r) => r.name))
  await now({ rooms_off: [cs.id] })
  expect(names()).toEqual(list.map((r) => r.name))
})

it('says so when a copy fails', async () => {
  await open()
  Object.assign(api, { copyText: async () => false })
  await click('Copiar seu IP em CS de domingo, 10.20.8.2')
  expect(shownToast()?.text).toBe('Não deu para copiar. Tente de novo.')
})

it('copies my address in a room and opens the room from its name', async () => {
  await open()
  await click('Copiar seu IP em CS de domingo, 10.20.8.2')
  expect(shownToast()?.text).toBe('Seu IP em CS de domingo copiado: 10.20.8.2')
  await click('CS de domingo')
  expect(title()).toBe('CS de domingo')
})

it('locks every switch while the service is stopped, with the restart where the app can do it', async () => {
  await open({ discord: discordOff, network: { state: 'no_service' }, service_stopped: true })
  expect(title()).toBe('Serviço parado · nada liga até reiniciar')
  expect([...document.querySelectorAll<HTMLButtonElement>('[role="switch"]')].every((s) => s.disabled)).toBe(true)
  expect(button('Reiniciar serviço')).toBeDefined()
  await now({ service_stopped: false })
  expect(button('Reiniciar serviço')).toBeUndefined()
})

it('says Discord may be offline, readable, when the service goes away with it in the tunnel', async () => {
  await open()
  await now({ discord: { ...discordOff, left_in_tunnel: true }, network: { state: 'no_service' } })
  expect(card().textContent).toContain('O Discord pode estar sem internet até o serviço voltar.')
  expect(card().classList).not.toContain('locked')
  expect(tunnelSwitch().disabled).toBe(true)
  await now({ discord: discordOff })
  expect(card().textContent).toContain('Sem o serviço do Shade, o túnel do Discord não liga.')
  expect(card().classList).toContain('locked')
})

it('tells the person to restart the PC only once the service stays away', async () => {
  vi.useFakeTimers()
  await open({ discord: discordOff, network: { state: 'no_service' } })
  expect(title()).toBe('Serviço fora do ar · nada liga até ele voltar')
  for (const tab of ['Arquivos', 'Salas', 'Início']) {
    await act(async () => [...document.querySelectorAll<HTMLElement>('header nav button')].find((b) => b.textContent!.startsWith(tab))!.click())
    expect(document.querySelector('[role="alert"]')).toBeNull()
  }
  await act(async () => vi.advanceTimersByTime(5000))
  expect(document.querySelector('[role="alert"]')!.textContent).toContain('Reinicie o PC')
})

it('offers to turn the rooms network on only once it stays off', async () => {
  vi.useFakeTimers()
  await open({ network: { state: 'off' } })
  expect(document.body.textContent).not.toContain('A rede das salas está desligada')
  await act(async () => vi.advanceTimersByTime(5000))
  expect(document.body.textContent).toContain('A rede das salas está desligada')
  await now({ rooms_off: rooms.map((r) => r.id) })
  expect(document.body.textContent).not.toContain('A rede das salas está desligada')
})

it('says what a room is to someone without one', async () => {
  await open({}, async () => [])
  expect(title()).toBe('Discord no túnel')
  expect(document.body.textContent).toContain('Nenhuma sala ainda')
  await click('Entrar com código')
  expect(document.querySelector('[role="dialog"]')).not.toBeNull()
})

it('shows only Discord on a server without rooms', async () => {
  await open({ network: { state: 'unavailable' } })
  expect(rows()).toHaveLength(0)
  expect(document.body.textContent).toContain('Este servidor está sem salas')
  expect(document.querySelectorAll('[role="switch"]')).toHaveLength(1)
})

it('says so when the rooms do not load', async () => {
  let list: () => Promise<Room[]> = () => Promise.reject(new Error('o servidor não respondeu'))
  await open({}, () => list())
  expect(document.querySelector('[role="alert"]')!.textContent).toContain('O servidor não respondeu.')
  list = async () => rooms
  await click('Tentar de novo')
  expect(rows()).toHaveLength(3)
})

it('opens the files and the phone login from its shortcuts', async () => {
  await open()
  await click('Entrar no celular')
  expect(document.querySelector('[role="dialog"]')!.textContent).toContain('celular')
  await click('Fechar')
  await click('Enviar arquivo')
  expect(title()).toBe('Arquivos')
  expect(document.body.textContent).toContain('Solte arquivos ou pastas aqui')
})
