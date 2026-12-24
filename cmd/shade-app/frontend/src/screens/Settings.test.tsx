// @vitest-environment jsdom
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { actor } from '../../dev/actor'
import { rooms, sampleApi, signedIn, signedOut, withNameTaken } from '../../dev/samples'
import { api } from '../api'
import { App } from '../App'

vi.mock('@wailsio/runtime', () => import('../../dev/runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

/** Whether the system starts the app, and why it refuses to change it. */
let starts: boolean
let refusal: string
const logout = vi.fn(async () => {})
let root: Root

beforeEach(() => {
  starts = true
  refusal = ''
  logout.mockClear()
})
afterEach(() => {
  act(() => root.unmount())
  document.body.replaceChildren()
})

async function open() {
  Object.assign(api, sampleApi, {
    reopenedScreen: async () => JSON.stringify({ name: 'settings' }),
    autostart: async () => starts,
    setAutostart: async (on: boolean) => {
      if (refusal) throw new Error(refusal)
      starts = on
    },
    logout,
  })
  root = createRoot(document.body.appendChild(document.createElement('div')))
  await act(async () => root.render(<App />))
}
const click = (name: string) => act(() => actor.click(name))
const switches = () => [...document.querySelectorAll('main [role="switch"]')]
const reportsSwitch = () => switches()[1]?.getAttribute('aria-checked')
const isOn = () => switches()[0].getAttribute('aria-checked') === 'true'
const alert = () => document.querySelector('main [role="alert"]')?.textContent

it('turns the start with the system off and on', async () => {
  await open()
  expect(isOn()).toBe(true)
  await click('Iniciar com o sistema')
  expect([starts, isOn()]).toEqual([false, false])
  await click('Iniciar com o sistema')
  expect([starts, isOn()]).toEqual([true, true])
})

it.each([true, false])('keeps showing what the system does when it refuses the change (starting: %s)', async (before) => {
  starts = before
  refusal = 'permissão negada'
  await open()
  await click('Iniciar com o sistema')
  expect(isOn()).toBe(before)
  expect(alert()).toBe('Não deu para mudar: permissão negada')

  refusal = ''
  await click('Iniciar com o sistema')
  expect(isOn()).toBe(!before)
  expect(alert()).toBeUndefined()
})

it('follows a change made in the settings of the system', async () => {
  await open()
  starts = false
  await act(async () => window.dispatchEvent(new Event('focus')))
  expect(isOn()).toBe(false)
})

it('leaves nothing to click while signing out, until the sign-in screen takes over', async () => {
  await open()
  await click('Sair da conta')
  expect(logout).toHaveBeenCalledOnce()
  await act(async () => actor.emit('state', { ...signedIn, signing_out: true }))
  expect(document.body.textContent).toContain('Saindo da conta…')
  expect(document.querySelector('button')).toBeNull()
  await act(async () => actor.emit('state', signedOut))
  expect(document.querySelector('main [role="switch"]')).toBeNull()
})

const nickname = () => document.querySelector<HTMLInputElement>('main form input')!
const save = () => document.querySelector<HTMLButtonElement>('main form [type="submit"]')!
const field = () => document.querySelector('main form')!.textContent
const type = (typed: string) => act(() => actor.fill('Apelido', typed))

it('shows the address a nickname gives, and saves it', async () => {
  await open()
  expect(nickname().value).toBe('Rafa')
  expect(field()).toContain('Seu endereço nas salas: rafa.shade')
  expect(save().disabled).toBe(true)

  await type(' Ráfa Lima ')
  expect(field()).toContain('Seu endereço nas salas vai ser rafa-lima.shade')
  api.updateNickname = vi.fn(async (nickname) =>
    actor.emit('state', { ...signedIn, account: { ...signedIn.account, nickname }, host_name: 'rafa-lima.shade' }),
  )
  await act(async () => save().click())
  expect(api.updateNickname).toHaveBeenCalledExactlyOnceWith('Ráfa Lima')
  expect(nickname().value).toBe('Ráfa Lima')
  expect(field()).toContain('Seu endereço nas salas: rafa-lima.shade')
  expect(save().disabled).toBe(true)
})

it('says beside the field why a nickname is refused, and keeps what was typed', async () => {
  await open()
  api.updateNickname = vi.fn(async () => {
    throw new Error('o endereço lia.shade já é de outra pessoa na sala Sexta; escolha outro apelido')
  })
  await type('L')
  await act(async () => save().click())
  expect(alert()).toBe('O apelido precisa ter pelo menos 2 caracteres.')
  expect(api.updateNickname).not.toHaveBeenCalled()

  await type('Lia')
  expect(alert()).toBeUndefined()
  await act(async () => save().click())
  expect(alert()).toBe('O endereço lia.shade já é de outra pessoa na sala Sexta; escolha outro apelido.')
  expect(nickname().value).toBe('Lia')

  await type('!!')
  expect(field()).toContain('Use pelo menos uma letra de A a Z ou um número')
})

it('follows a nickname changed on another device, but not over what is being typed', async () => {
  await open()
  const renamed = (nickname: string) =>
    act(async () => actor.emit('state', { ...signedIn, account: { ...signedIn.account, nickname } }))
  await renamed('Rafael')
  expect(nickname().value).toBe('Rafael')
  await type('Rafinha')
  await renamed('Rafa')
  expect(nickname().value).toBe('Rafinha')
})

it('names the rooms where someone who arrived first has the address', async () => {
  const [valheim, cs] = rooms
  api.rooms = sampleApi.rooms!
  await open()
  await act(async () => {
    api.rooms = async () => [withNameTaken(valheim, 'Rafa'), cs]
    actor.emit('rooms', null)
  })
  expect(field()).toContain(`Em ${valheim.name}, ele é de quem chegou antes.`)
  await type('Rafael')
  expect(field()).not.toContain('chegou antes')
})

const channel = (name: string) =>
  [...document.querySelectorAll<HTMLButtonElement>('main [role="radio"]')].find((r) => r.textContent === name)!
const chosen = () => document.querySelector('main [role="radio"][aria-checked="true"]')?.textContent
const page = () => document.querySelector('main')!.textContent

it('starts on Estável, and changes channel once the service saved it', async () => {
  await open()
  expect(chosen()).toBe('Estável')
  expect(page()).toContain('No Beta, as novidades chegam antes e podem ter falhas; ao sair, você fica na versão que tem até a próxima estável.')

  let saved = () => {}
  api.setUpdateChannel = vi.fn(() => new Promise<void>((resolve) => (saved = resolve)))
  await click('Beta')
  await click('Beta')
  expect(api.setUpdateChannel).toHaveBeenCalledExactlyOnceWith('beta')
  expect(chosen()).toBe('Estável')
  await act(async () => {
    actor.emit('state', { ...signedIn, update_channel: 'beta' })
    saved()
  })
  expect(chosen()).toBe('Beta')
  expect(page()).toContain('As novidades chegam antes e podem ter falhas; ao sair')
})

it('says why the channel did not change, until it does', async () => {
  await open()
  api.setUpdateChannel = async () => {
    throw new Error('disco cheio')
  }
  await click('Beta')
  expect(chosen()).toBe('Estável')
  expect(alert()).toBe('Não deu para mudar: disco cheio')
  api.setUpdateChannel = async () => actor.emit('state', { ...signedIn, update_channel: 'beta' })
  await click('Beta')
  expect(chosen()).toBe('Beta')
  expect(alert()).toBeUndefined()
})

it('tells someone who left Beta that nothing is downgraded', async () => {
  await open()
  await act(async () => actor.emit('state', { ...signedIn, version: 'v2.1.0-beta.1' }))
  expect(page()).toContain('Você fica nesta versão de teste até sair uma estável mais nova.')
})

it('cannot change the channel without the service', async () => {
  await open()
  await act(async () => actor.emit('state', { ...signedIn, network: { state: 'no_service' }, update_channel: '' }))
  expect(channel('Beta').disabled).toBe(true)
  expect(chosen()).toBeUndefined()
  expect(alert()).toContain('O serviço do Shade não está respondendo.')
})

it('offers no channel to a build that never updates', async () => {
  await open()
  await act(async () => actor.emit('state', { ...signedIn, version: 'dev' }))
  expect(channel('Beta')).toBeUndefined()
  expect(page()).toContain('não se atualiza sozinha')
})

it('turns the error reports of this computer off and on', async () => {
  await open()
  const asked: boolean[] = []
  api.setErrorReports = async (on) => {
    asked.push(on)
    actor.emit('state', { ...signedIn, error_reports: on ? 'on' : 'off' })
  }
  expect(reportsSwitch()).toBe('true')
  await click('Enviar relatórios de erro')
  expect(reportsSwitch()).toBe('false')
  await click('Enviar relatórios de erro')
  expect(reportsSwitch()).toBe('true')
  expect(asked).toEqual([false, true])

  api.setErrorReports = async () => {
    throw new Error('disco cheio')
  }
  await click('Enviar relatórios de erro')
  expect(reportsSwitch()).toBe('true')
  expect(alert()).toBe('Não deu para mudar: disco cheio')
})

it('offers no switch for a service that sends no error reports', async () => {
  await open()
  await act(async () => actor.emit('state', { ...signedIn, error_reports: '' }))
  expect(switches()).toHaveLength(1)
})
