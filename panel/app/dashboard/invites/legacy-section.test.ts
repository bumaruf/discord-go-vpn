import { describe, expect, it } from 'vitest'
import { legacySection } from './legacy-section'

const now = new Date('2027-02-01T12:00:00Z')

describe('legacySection', () => {
  it('hides the section without v1 tokens: new people come in through signup links', () => {
    expect(legacySection({ count: 0, cutoff: null, now })).toBeNull()
    expect(legacySection({ count: 0, cutoff: '2027-03-01T00:00:00Z', now })).toBeNull()
  })

  it('keeps creating tokens while there is no cutoff', () => {
    const section = legacySection({ count: 2, cutoff: null, now })
    expect(section?.canCreate).toBe(true)
    expect(section?.note).toContain('data de corte')
  })

  it('says until when the tokens work, in the date the server was given', () => {
    const section = legacySection({ count: 2, cutoff: '2027-03-01T00:00:00Z', now })
    expect(section?.canCreate).toBe(true)
    expect(section?.note).toContain('até 01/03/2027')
  })

  it('stops creating tokens the server refuses once the cutoff passed', () => {
    const section = legacySection({ count: 2, cutoff: '2027-02-01T12:00:00Z', now })
    expect(section?.canCreate).toBe(false)
    expect(section?.note).toContain('desde 01/02/2027')
  })
})
