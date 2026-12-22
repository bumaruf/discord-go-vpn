// @vitest-environment jsdom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, expect, it } from 'vitest'
import { Eclipse } from './Eclipse'
import type { SwitchState } from './Switch'

const g = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }
g.IS_REACT_ACT_ENVIRONMENT = true

afterEach(() => document.body.replaceChildren())

/** Whether the moon plays its phase in each of these states, one after the other. */
function phases(...states: SwitchState[]) {
  const box = document.body.appendChild(document.createElement('div'))
  const root = createRoot(box)
  return states.map((state) => {
    act(() => root.render(<Eclipse state={state} />))
    return box.querySelector('.animate-eclipse') !== null
  })
}

it('plays its phase while connecting, and lets it end when it connects first', () => {
  expect(phases('off', 'connecting', 'on')).toEqual([false, true, true])
})

it('stays a crescent when it was on and reconnects', () => {
  expect(phases('on', 'connecting', 'on')).toEqual([false, false, false])
  expect(phases('connecting', 'on', 'connecting')).toEqual([true, true, false])
})

it('plays again after it was off', () => {
  expect(phases('connecting', 'error', 'connecting')).toEqual([true, false, true])
})
