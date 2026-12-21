import { expect, it } from 'vitest'
import { switchedOn } from './Switch'

it('reads as on while it connects, and as off when it failed', () => {
  expect(switchedOn('off')).toBe(false)
  expect(switchedOn('connecting')).toBe(true)
  expect(switchedOn('on')).toBe(true)
  expect(switchedOn('error')).toBe(false)
})
