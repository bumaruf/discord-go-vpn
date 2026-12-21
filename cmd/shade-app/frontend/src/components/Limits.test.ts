import { expect, it } from 'vitest'
import { limitOptions } from './Limits'

const shown = (options: ReturnType<typeof limitOptions>) => options.map((o) => o.value)
const refused = (options: ReturnType<typeof limitOptions>) => options.filter((o) => o.disabled).map((o) => o.value)

it('offers the ready-made limits', () => {
  expect(shown(limitOptions(8))).toEqual([2, 5, 8, 16, 32])
})

it('offers a current limit that is none of them, in its place', () => {
  expect(shown(limitOptions(12))).toEqual([2, 5, 8, 12, 16, 32])
  expect(shown(limitOptions(253))).toEqual([2, 5, 8, 16, 32, 253])
})

it('refuses a limit below who is already in the room, never the current one', () => {
  expect(refused(limitOptions(6, 6))).toEqual([2, 5])
  expect(refused(limitOptions(8, 5))).toEqual([2])
})

it('offers the server default first, only when creating', () => {
  expect(shown(limitOptions(0, 0, true))).toEqual([0, 2, 5, 8, 16, 32])
  expect(refused(limitOptions(0, 0, true))).toEqual([])
})
