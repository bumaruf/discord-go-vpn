// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { leaveBrowserOut } from './browser'

const system = vi.hoisted(() => ({ debug: false }))
vi.mock('@wailsio/runtime', () => ({ System: { IsDebug: () => system.debug } }))

let off: () => void
beforeEach(() => {
  system.debug = false
  document.body.innerHTML = '<p class="selectable">10.20.3.4</p><input />'
  off = leaveBrowserOut()
})
afterEach(() => off())

const refused = (e: Event, on = 'p') => {
  document.querySelector(on)!.dispatchEvent(e)
  return e.defaultPrevented
}
const how = { bubbles: true, cancelable: true }
const key = (init: KeyboardEventInit) => new KeyboardEvent('keydown', { ...how, ...init })
const drag = (type: string, types: string[]) => Object.assign(new Event(type, how), { dataTransfer: { types } })

it('opens no menu, on fields and selectable text too', () => {
  expect(refused(new MouseEvent('contextmenu', how))).toBe(true)
  expect(refused(new MouseEvent('contextmenu', how), 'input')).toBe(true)
})

it.each<KeyboardEventInit>([
  { key: 'F12' },
  { key: 'I', ctrlKey: true, shiftKey: true },
  { key: 'J', ctrlKey: true, shiftKey: true },
  { key: 'C', ctrlKey: true, shiftKey: true },
  { key: 'F5' },
  { key: 'r', ctrlKey: true },
  { key: 'R', ctrlKey: true, shiftKey: true },
  { key: 'p', ctrlKey: true },
  { key: 'f', ctrlKey: true },
  { key: '+', ctrlKey: true },
  { key: '-', ctrlKey: true },
  { key: '0', ctrlKey: true },
  { key: 'ArrowLeft', altKey: true },
  { key: 'ArrowRight', altKey: true },
])('refuses the browser key %o', (init) => {
  expect(refused(key(init), 'input')).toBe(true)
})

it.each<KeyboardEventInit>([
  ...['c', 'x', 'v', 'a', 'z', 'ArrowLeft', 'Backspace'].map((k) => ({ key: k, ctrlKey: true })),
  { key: 'r' },
  { key: 'P', shiftKey: true },
  { key: 'ArrowLeft' },
  { key: 'Tab' },
  { key: 'F4', altKey: true },
  // AltGr types with both.
  { key: '/', ctrlKey: true, altKey: true },
])('leaves %o to the page', (init) => {
  expect(refused(key(init), 'input')).toBe(false)
})

it('refuses the zoom of the wheel, and not its scroll', () => {
  expect(refused(new WheelEvent('wheel', { ...how, ctrlKey: true }))).toBe(true)
  expect(refused(new WheelEvent('wheel', how))).toBe(false)
})

it('refuses the mouse’s back and forward, and not its other buttons', () => {
  expect([0, 1, 3, 4].map((button) => refused(new MouseEvent('mouseup', { ...how, button })))).toEqual([false, false, true, true])
})

it('drags nothing out, and lets nothing dropped open in the window', () => {
  expect(refused(drag('dragstart', []))).toBe(true)
  expect(refused(drag('drop', ['text/uri-list']))).toBe(true)
  expect(refused(drag('drop', ['text/plain']), 'input')).toBe(false)
})

it('leaves dropped files to Wails', () => {
  expect(refused(drag('dragover', ['Files']))).toBe(false)
  expect(refused(drag('drop', ['Files']))).toBe(false)
})

it('keeps the browser on a development build', () => {
  system.debug = true
  expect(refused(new MouseEvent('contextmenu', how))).toBe(false)
  expect(refused(key({ key: 'F12' }))).toBe(false)
})
