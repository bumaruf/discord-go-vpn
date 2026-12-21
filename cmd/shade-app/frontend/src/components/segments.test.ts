import { describe, expect, it } from 'vitest'
import { reachableSegment, segmentForKey } from './segments'

const limits = [
  { value: 2, label: '2', disabled: true },
  { value: 5, label: '5' },
  { value: 8, label: '8' },
]

describe('segmentForKey', () => {
  it('walks with the arrows, around the ends and past the disabled ones', () => {
    expect(segmentForKey(limits, 5, 'ArrowRight')).toBe(8)
    expect(segmentForKey(limits, 8, 'ArrowRight')).toBe(5)
    expect(segmentForKey(limits, 5, 'ArrowLeft')).toBe(8)
    expect(segmentForKey(limits, 8, 'ArrowUp')).toBe(5)
  })
  it('jumps to the ends with Home and End', () => {
    expect(segmentForKey(limits, 8, 'Home')).toBe(5)
    expect(segmentForKey(limits, 5, 'End')).toBe(8)
  })
  it('ignores the other keys', () => {
    expect(segmentForKey(limits, 5, 'a')).toBeUndefined()
    expect(segmentForKey(limits, 5, 'Tab')).toBeUndefined()
  })
  it('has nowhere to go when every option is disabled', () => {
    expect(segmentForKey([limits[0]], 2, 'ArrowRight')).toBeUndefined()
  })
})

describe('reachableSegment', () => {
  it('is the chosen option', () => {
    expect(reachableSegment(limits, 8)).toBe(8)
  })
  it('is the first enabled one when the chosen is disabled or not offered', () => {
    expect(reachableSegment(limits, 2)).toBe(5)
    expect(reachableSegment(limits, 99)).toBe(5)
  })
})
