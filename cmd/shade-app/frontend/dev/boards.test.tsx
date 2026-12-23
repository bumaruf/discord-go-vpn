// @vitest-environment jsdom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { expect, it, vi } from 'vitest'
import { api } from '../src/api'
import { boards } from './boards'
import { sampleApi } from './samples'

vi.mock('@wailsio/runtime', () => import('./runtime'))

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no layout to scroll.
Element.prototype.scrollIntoView = () => {}

it('draws every tooltip itself (Tip.tsx), with no native title', async () => {
  const titled = []
  for (const [id, board] of Object.entries(boards)) {
    Object.assign(api, sampleApi, board.api)
    const root = createRoot(document.body.appendChild(document.createElement('div')))
    await act(async () => root.render(board.render()))
    const native = [...document.querySelectorAll('[title]:not(#discord-status)')]
    titled.push(...native.map((el) => `${id}: ${el.getAttribute('title')}`))
    await act(async () => root.unmount())
    document.body.replaceChildren()
  }
  expect(titled).toEqual([])
})
