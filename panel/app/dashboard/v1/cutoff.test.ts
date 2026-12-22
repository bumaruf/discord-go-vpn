import { describe, expect, it } from 'vitest'
import { cutoffView } from './cutoff'

const now = new Date('2027-02-01T12:00:00Z')

describe('cutoffView', () => {
  it('shows until when the tokens work, as a UTC date like LEGACY_CUTOFF, and the days left', () => {
    expect(cutoffView('2027-03-01T00:00:00Z', now)).toMatchObject({
      working: true,
      label: 'Os tokens valem até',
      headline: '1 de março de 2027',
      note: expect.stringContaining('Faltam 28 dias'),
    })
  })

  it('counts the last day in the singular', () => {
    expect(cutoffView('2027-02-02T00:00:00Z', now).note).toContain('Falta 1 dia')
  })

  it('stops creating and reactivating tokens the server refuses once the cutoff passed', () => {
    expect(cutoffView('2027-02-01T12:00:00Z', now)).toMatchObject({
      working: false,
      label: 'Os tokens deixaram de valer em',
      headline: '1 de fevereiro de 2027',
    })
  })

  it('keeps creating tokens while the server has no cutoff', () => {
    expect(cutoffView(null, now)).toMatchObject({ working: true, headline: 'Sem data definida' })
  })

  it("doesn't call an unanswered cutoff an unset one, and leaves refusing to the server", () => {
    expect(cutoffView(undefined, now)).toMatchObject({
      working: true,
      headline: 'Não informado',
      note: 'O servidor não informou a data. Recarregue a página para tentar de novo.',
    })
  })
})
