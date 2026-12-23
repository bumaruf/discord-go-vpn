// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it } from 'vitest'
import { watchEditing } from './editing'

let told: boolean[]
let off: () => void
beforeEach(() => {
  document.body.innerHTML = '<input id="name" value="Rafa"/><input id="code"/>'
  told = []
  off = watchEditing((editing) => told.push(editing))
})
afterEach(() => off())

const settle = () => new Promise((done) => setTimeout(done))
const field = (id: string) => document.querySelector<HTMLInputElement>(`#${id}`)!
async function type(id: string, text: string) {
  field(id).focus()
  field(id).value = text
  field(id).dispatchEvent(new Event('input', { bubbles: true }))
  await settle()
}

it('is editing while a field has a text of the person', async () => {
  field('name').focus()
  await settle()
  expect(told).toEqual([])
  await type('code', '12')
  await type('code', '')
  await type('name', 'Rafael')
  await type('name', 'Rafa')
  expect(told).toEqual([true, false, true, false])
})

it('stops once the field goes away, as after sending it', async () => {
  await type('code', '12')
  field('code').remove()
  await settle()
  expect(told).toEqual([true, false])
})

it('counts an open dialog', async () => {
  const dialog = document.body.appendChild(document.createElement('div'))
  dialog.setAttribute('role', 'dialog')
  await settle()
  dialog.remove()
  await settle()
  expect(told).toEqual([true, false])
})
