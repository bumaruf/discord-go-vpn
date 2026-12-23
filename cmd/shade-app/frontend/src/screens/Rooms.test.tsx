// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { hover, unhover } from '../../dev/hover'
import { room as sampleRoom, rooms, sampleApi, signedIn, signedOut, withNameTaken } from '../../dev/samples'
import { api, type Network, type PathKind, type Room, type State } from '../api'
import { App } from '../App'
import { shownToast, toast } from '../components/toast'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}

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
  vi.useRealTimers()
  act(() => root.unmount())
  document.body.replaceChildren()
})

async function open(screen: object, more: Partial<State> = {}) {
  Object.assign(api, sampleApi, {
    state: async () => ({ ...signedIn, ...more }), reopenedScreen: async () => JSON.stringify(screen),
    rooms: async () => list,
    copyText,
  })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
const click = (name: string) => act(() => actor.click(name))
const card = (room: Room) =>
  [...document.querySelectorAll<HTMLElement>('nav[aria-label="Suas salas"] li button')].find((b) => b.firstChild?.textContent === room.name)!
const pick = (room: Room) => act(async () => card(room).click())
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
  await click('Copiar o nome de Lia, lia.shade')
  expect(copyText).toHaveBeenLastCalledWith('lia.shade')
  expect(shownToast()?.text).toBe('Nome de Lia copiado: lia.shade')
  await click('Convidar')
  expect(copyText).toHaveBeenLastCalledWith(expect.stringContaining('/s/K7Q4MX'))
  expect(shownToast()?.text).toMatch(/^Convite copiado/)
})

it('invites only by the button at the top, even with nobody else online', async () => {
  await open({ name: 'room', id: minecraft.id })
  expect([...document.querySelectorAll('button')].filter((b) => /convi/i.test(b.textContent!)).map((b) => b.textContent)).toEqual(['Convidar'])
  expect(document.body.textContent).not.toContain('Ninguém mais online agora')
})

it('closes the new room screen back on the room it covered', async () => {
  await open({ name: 'room', id: cs.id })
  await click('Entrar com código')
  expect(document.querySelector('[role="dialog"]')).not.toBeNull()
  await click('Fechar')
  expect(document.querySelector('[role="dialog"]')).toBeNull()
  expect(shown()).toBe(cs.name)
})

const joined = sampleRoom('Quinta do Lethal', 'Q7L5NX', '10.20.1.0/24', valheim.members)

it('keeps the room nobody picked when another comes before it', async () => {
  await open({ name: 'rooms' })
  await change([joined, ...rooms])
  expect(shown()).toBe(valheim.name)
})

it('tells of a room that went away on another tab once the rooms are back', async () => {
  await open({ name: 'room', id: cs.id })
  await click('Arquivos')
  await change([valheim, minecraft])
  expect(shownToast()?.text).toBe('nada ainda')
  await act(async () => [...document.querySelectorAll<HTMLElement>('header nav button')][1].click())
  expect(shown()).toBe(valheim.name)
  expect(shownToast()?.text).toBe(`Você não está mais em ${cs.name}`)
})

it('opens the room just created, even before the server lists it', async () => {
  await open({ name: 'new', mode: 'create' })
  api.createRoom = async () => joined
  api.rooms = () => new Promise(() => {})
  await act(() => actor.fill('Nome da sala', joined.name))
  await click('Criar e copiar convite')
  expect(shown()).toBe(joined.name)
  expect(document.querySelector('[role="dialog"]')).toBeNull()
})

it('says the owner deleted the room, and not that it is gone', async () => {
  await open({ name: 'room', id: cs.id })
  api.deleteRoom = async () => {}
  api.rooms = () => new Promise(() => {})
  await click('Gerenciar a sala')
  await click('Apagar sala')
  await click('Apagar sala')
  expect(shown()).toBe(valheim.name)
  expect(shownToast()?.text).toBe(`${cs.name} foi apagada`)
})

it('tells of a room the person left, joined again and was taken out of', async () => {
  await open({ name: 'room', id: valheim.id })
  api.leaveRoom = async () => {
    list = [cs, minecraft]
  }
  await click('Sair da sala')
  await act(async () => document.querySelector<HTMLElement>('[role="dialog"] [type="submit"]')!.click())
  await change(rooms)
  await pick(valheim)
  await change([cs, minecraft])
  expect(shownToast()?.text).toBe(`Você não está mais em ${valheim.name}`)
})

it('drops an older list that arrives after a newer one', async () => {
  await open({ name: 'room', id: valheim.id })
  let answerOld = (_: Room[]) => {}
  api.rooms = () => new Promise((resolve) => (answerOld = resolve))
  await act(async () => actor.emit('rooms', null))
  api.rooms = async () => rooms
  await act(async () => actor.emit('rooms', null))
  await act(async () => answerOld([cs]))
  expect(shown()).toBe(valheim.name)
})

it('starts another account without the rooms of the one before', async () => {
  await open({ name: 'room', id: valheim.id })
  await act(async () => actor.emit('state', signedOut))
  list = [cs]
  await act(async () => actor.emit('state', signedIn))
  await act(async () => [...document.querySelectorAll<HTMLElement>('header nav button')][1].click())
  expect(shown()).toBe(cs.name)
  expect(shownToast()?.text).toBe('nada ainda')
})

const network = (n: Network): Partial<State> => ({ network: n })

it.each<[string, Partial<State>, RegExp, string | null]>([
  ['stopped', { ...network({ state: 'no_service' }), service_stopped: true }, /serviço do Shade está parado/, 'Reiniciar serviço'],
  ['not answering', network({ state: 'no_service' }), /não está respondendo.*Reinicie o PC/, null],
  ['off', network({ state: 'off' }), /rede das salas está desligada/, 'Ligar'],
  ['dropping', network({ state: 'retrying', error: 'sem resposta' }), /rede das salas caiu.*sem resposta/, null],
])('says why the rooms are out of reach: %s', async (_, more, text, action) => {
  vi.useFakeTimers()
  await open({ name: 'rooms' }, more)
  await act(async () => vi.advanceTimersByTime(5000))
  const notice = document.querySelector('[role="alert"], [role="note"]')!
  expect(notice.textContent).toMatch(text)
  expect(notice.querySelector('button')?.textContent ?? null).toBe(action)
  expect(shown()).toBe(valheim.name)
})

it('shows only why there are no rooms on a server without them', async () => {
  await open({ name: 'rooms' }, network({ state: 'unavailable' }))
  expect(shown()).toBe('Este servidor está sem salas')
  expect(document.querySelector('nav[aria-label="Suas salas"]')).toBeNull()
})

const nickname = () => document.querySelector<HTMLInputElement>('section form input')
const press = (key: string) =>
  act(async () => nickname()!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })))
const submit = () => act(async () => nickname()!.form!.requestSubmit())
const refused = () => document.querySelector('section form [role="alert"]')?.textContent

it('gives my name in the room to pass on, and says when it reaches nobody', async () => {
  await open({ name: 'rooms' })
  expect(text()).toContain('Seu nome nesta sala · Passe aos amigos para entrarem no seu jogo')
  await click('Copiar rafa.shade')
  expect(copyText).toHaveBeenLastCalledWith('rafa.shade')
  expect(shownToast()?.text).toBe('Seu nome copiado: rafa.shade')
  await act(async () => actor.emit('state', { ...signedIn, network: { state: 'off' } }))
  expect(text()).toContain('Sem a rede das salas, ninguém alcança você')
})

it('changes my nickname in the room, which stays on screen', async () => {
  await open({ name: 'room', id: valheim.id })
  await click('Editar meu nome')
  expect([nickname()!.value, document.activeElement]).toEqual(['Rafa', nickname()])
  expect(text()).toContain('Muda em todas as salas')
  await act(() => actor.fill('Seu apelido', 'Ráfa Lima'))
  expect(text()).toContain('Seu endereço nas salas vai ser rafa-lima.shade')

  api.updateNickname = vi.fn(async (nickname) =>
    actor.emit('state', { ...signedIn, account: { ...signedIn.account, nickname }, host_name: 'rafa-lima.shade' }),
  )
  await submit()
  expect(api.updateNickname).toHaveBeenCalledExactlyOnceWith('Ráfa Lima')
  expect([shown(), nickname()]).toEqual([valheim.name, null])
  expect(document.activeElement?.getAttribute('aria-label')).toBe('Editar meu nome')
  await click('Copiar rafa-lima.shade')
})

it('drops the edit on Esc, and saves nothing when nothing changed', async () => {
  await open({ name: 'room', id: valheim.id })
  api.updateNickname = vi.fn(async () => {})
  await click('Editar meu nome')
  await act(() => actor.fill('Seu apelido', 'Rafael'))
  await press('Escape')
  expect(nickname()).toBeNull()
  expect(document.activeElement?.getAttribute('aria-label')).toBe('Editar meu nome')
  await click('Editar meu nome')
  expect(nickname()!.value).toBe('Rafa')
  await submit()
  expect(nickname()).toBeNull()
  expect(api.updateNickname).not.toHaveBeenCalled()
})

it('says in the card why the nickname is refused, and keeps what was typed', async () => {
  await open({ name: 'room', id: valheim.id })
  api.updateNickname = () => Promise.reject(new Error('o endereço lia.shade já é de outra pessoa na sala Sexta; escolha outro apelido'))
  await click('Editar meu nome')
  await act(() => actor.fill('Seu apelido', 'L'))
  await submit()
  expect(refused()).toBe('O apelido precisa ter pelo menos 2 caracteres.')
  await act(() => actor.fill('Seu apelido', 'Lia'))
  expect(refused()).toBeUndefined()
  await submit()
  expect(refused()).toBe('O endereço lia.shade já é de outra pessoa na sala Sexta; escolha outro apelido.')
  expect(nickname()!.value).toBe('Lia')
})

it('gives only the IP where someone with my name arrived first, and invites to change it', async () => {
  list = [withNameTaken(valheim, 'Rafa')]
  await open({ name: 'rooms' })
  expect(text()).toContain('Seu IP nesta sala')
  expect(text()).toContain('Nesta sala, rafa.shade é de quem chegou antes: só o IP leva até você.')
  expect(document.querySelector('[aria-label="Copiar rafa.shade"]')).toBeNull()
  await click('Copiar IP')
  expect(copyText).toHaveBeenLastCalledWith('10.20.3.4')
  await click('Mudar meu apelido')
  expect(nickname()!.value).toBe('Rafa')

  // The room, not read again yet, still says it of the old name.
  api.updateNickname = async (nickname) =>
    actor.emit('state', { ...signedIn, account: { ...signedIn.account, nickname }, host_name: 'rafael.shade' })
  await act(() => actor.fill('Seu apelido', 'Rafael'))
  await submit()
  expect(document.querySelector('[aria-label="Copiar rafael.shade"]')).not.toBeNull()
})

it('invites someone without a nickname to choose one', async () => {
  await open({ name: 'rooms' }, { account: { ...signedIn.account, nickname: '' }, host_name: undefined })
  await click('Agora não')
  expect(text()).toContain('Seu IP nesta sala')
  await click('Escolher apelido')
  expect(nickname()!.value).toBe('')
})

it('shows my name even before the room has an address for me', async () => {
  list = [{ ...valheim, members: valheim.members.slice(1) }]
  await open({ name: 'rooms' })
  expect(text()).toContain('Você ainda não tem um IP nesta sala.')
  expect(document.querySelector('[aria-label="Copiar rafa.shade"]')).not.toBeNull()
})

it('copies the IP of a member whose name is someone else’s', async () => {
  list = [withNameTaken(valheim, 'Lia')]
  await open({ name: 'rooms' })
  expect(document.querySelector('[aria-label^="Copiar o nome de Lia"]')).toBeNull()
  await click('Copiar o IP de Lia, 10.20.3.1')
  expect(copyText).toHaveBeenLastCalledWith('10.20.3.1')
})

const text = () => document.body.textContent
const roomSwitch = () => document.querySelector<HTMLElement>(`[role="switch"][aria-label="Conexão com a sala ${valheim.name}"]`)!
const member = (name: string) =>
  [...document.querySelectorAll('section li')].find((li) => [...li.querySelectorAll('span')].some((s) => s.textContent === name))!.textContent

it('turns the room off from its own screen, which follows', async () => {
  await open({ name: 'room', id: valheim.id })
  expect(member('Lia')).toContain('rede local')
  expect(member('Caio')).toContain('pelo servidor')
  api.switchRoom = vi.fn(async () => actor.emit('state', { ...signedIn, rooms_off: [valheim.id] }))
  await act(async () => roomSwitch().click())
  expect(api.switchRoom).toHaveBeenCalledExactlyOnceWith(valheim.id, false)
  expect(roomSwitch().getAttribute('aria-checked')).toBe('false')
  expect(document.querySelector('section [aria-live]')!.textContent).toBe('Desligada')
  expect(text()).toContain('Ligue a sala para alcançarem você')
  expect(member('Rafa')).toContain('desligado')
  for (const name of ['Lia', 'Caio']) expect(member(name)).toMatch(/online$/)
  expect(card(valheim).textContent).toBe(
    `${valheim.name}desligada · Lia, Caio online · 1 desligado`,
  )
})

it('has no room turned off by the service being down', async () => {
  await open({ name: 'room', id: valheim.id }, network({ state: 'no_service' }))
  expect(member('Rafa')).toContain('offline')
  expect(document.querySelector('nav[aria-label="Suas salas"]')!.textContent).not.toContain('desligada')
})

it('shows on the home screen what the room’s own screen turned off', async () => {
  await open({ name: 'room', id: valheim.id })
  api.switchRoom = async () => actor.emit('state', { ...signedIn, rooms_off: [valheim.id] })
  await act(async () => roomSwitch().click())
  await click('Início')
  expect(roomSwitch().getAttribute('aria-checked')).toBe('false')
})

it('says why the switch failed, until the next click', async () => {
  await open({ name: 'room', id: valheim.id })
  api.switchRoom = () => Promise.reject(new Error('não consegui gravar os ajustes'))
  await act(async () => roomSwitch().click())
  expect(document.querySelector('section [role="alert"]')!.textContent).toBe('Não consegui gravar os ajustes.')
  api.switchRoom = async () => {}
  await act(async () => roomSwitch().click())
  expect(document.querySelector('section [role="alert"]')).toBeNull()
})

it('says why the room is taking long to turn on', async () => {
  await open({ name: 'room', id: valheim.id }, network({ state: 'connected', addresses: [], error: 'sem resposta' }))
  expect(document.querySelector('section [aria-live]')!.textContent).toBe('Conectando…')
  expect(text()).toContain('Seu nome nesta sala · Tentando de novo: sem resposta')
})

it('tells the paths apart and explains each one, by focus and by pointer', async () => {
  await open({ name: 'room', id: valheim.id })
  expect(text()).toContain('1 na rede local · 1 pelo servidor')
  const tip = () => document.querySelector('[role="tooltip"]')?.textContent
  await act(() => actor.focus('rede local'))
  expect(tip()).toContain('mesma rede')
  expect(document.activeElement!.getAttribute('aria-describedby')).toBe(document.querySelector('[role="tooltip"]')!.id)
  await act(() => actor.focus('pelo servidor'))
  expect(tip()).toContain('ping fica maior')
  await act(async () => (document.activeElement as HTMLElement).blur())
  expect(tip()).toBeUndefined()
  const lan = [...document.querySelectorAll('[tabindex="0"]')].find((e) => e.textContent === 'rede local')!
  await act(async () => void hover(lan))
  expect(tip()).toContain('mesma rede')
  await act(async () => void unhover(lan))
  expect(tip()).toBeUndefined()

  await act(async () => actor.emit('state', { ...signedIn, network: { ...signedIn.network, paths: { lia: 'internet', caio: 'trying' } } }))
  expect(member('Lia')).toContain('direto (P2P)')
  expect(member('Caio')).toContain('tentando direto…')

  // Not by colour alone.
  const icons = async (kind: PathKind) => {
    await act(async () => actor.emit('state', { ...signedIn, network: { ...signedIn.network, paths: { lia: kind } } }))
    return document.querySelector('li [tabindex="0"] svg')!.innerHTML
  }
  const shapes = [await icons('lan'), await icons('internet'), await icons('trying'), await icons('server')]
  expect(new Set(shapes).size).toBe(4)
})

it('leaves no tooltip over what a button opened', async () => {
  await open({ name: 'room', id: cs.id })
  expect(document.querySelector('[title]')).toBeNull()
  const manage = document.querySelector('[aria-label="Gerenciar a sala"]')!
  await act(async () => hover(manage))
  expect(document.querySelector('[role="tooltip"]')!.textContent).toBe('Gerenciar a sala')
  await click('Gerenciar a sala')
  expect(document.querySelector('[title]')).toBeNull()
  expect(document.querySelector('[role="dialog"]')).not.toBeNull()
  expect(document.querySelector('[role="tooltip"]')).toBeNull()
})
