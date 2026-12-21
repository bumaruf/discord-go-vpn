import { describe, expect, it } from 'vitest'
import { wrapFocus } from './focus'

describe('wrapFocus', () => {
  it('leaves Tab between two controls to the browser', () => {
    expect(wrapFocus(0, 3, false)).toBeNull()
    expect(wrapFocus(2, 3, true)).toBeNull()
  })
  it('goes from the last control to the first, and back', () => {
    expect(wrapFocus(2, 3, false)).toBe(0)
    expect(wrapFocus(0, 3, true)).toBe(2)
  })
  it('brings focus that is on none of them back inside', () => {
    expect(wrapFocus(-1, 3, false)).toBe(0)
    expect(wrapFocus(-1, 3, true)).toBe(2)
  })
})
