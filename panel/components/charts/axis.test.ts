import { describe, expect, it } from 'vitest'
import { evenlySpaced, rateAxis, volumeAxis } from './axis'

const GB = 1024 ** 3

describe('volumeAxis', () => {
  it('tops at a round value above the largest, with the unit only on top', () => {
    const axis = volumeAxis(31 * GB)
    expect(axis.ticks).toEqual([0, 20 * GB, 40 * GB])
    expect(axis.ticks.map(axis.format)).toEqual(['0', '20', '40 GB'])
  })

  it('moves to the next unit instead of passing 1024', () => {
    const axis = volumeAxis(1010 * GB)
    expect(axis.ticks.map(axis.format)).toEqual(['0', '0,5', '1 TB'])
  })

  it('keeps a value that is already round', () => {
    expect(volumeAxis(20 * GB).ticks.at(-1)).toBe(20 * GB)
  })
})

describe('rateAxis', () => {
  it('writes rates as the app does', () => {
    const axis = rateAxis(10_400_000)
    expect(axis.ticks.map(axis.format)).toEqual(['0', '6', '12 Mb/s'])
  })

  it('still has a scale when nothing goes through', () => {
    const axis = rateAxis(0)
    expect(axis.ticks.map(axis.format)).toEqual(['0', '5', '10 kb/s'])
  })
})

describe('evenlySpaced', () => {
  it('keeps the first and the last', () => {
    const days = Array.from({ length: 30 }, (_, i) => i)
    expect(evenlySpaced(days, 5)).toEqual([0, 7, 15, 22, 29])
  })

  it('keeps everything when there are few', () => {
    expect(evenlySpaced(['a', 'b', 'c'], 5)).toEqual(['a', 'b', 'c'])
    expect(evenlySpaced([], 5)).toEqual([])
  })
})
