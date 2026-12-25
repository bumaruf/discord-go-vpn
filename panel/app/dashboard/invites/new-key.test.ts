import { describe, expect, it } from 'vitest'
import { newKeySummary } from './new-key'

const NOW = new Date('2026-12-24T18:00:00Z').getTime()

describe('newKeySummary', () => {
  it.each([
    [5, 7, 'Até 5 pessoas criam conta com esta chave, até 31/12.'],
    [1, 1, 'Uma pessoa cria conta com esta chave, até 25/12.'],
    [null, 30, 'Quem tiver esta chave cria conta, até 23/01.'],
    [10, 0, 'Até 10 pessoas criam conta com esta chave, sem validade.'],
    [null, 0, 'Quem tiver esta chave cria conta, sem validade.'],
  ])('sums up %s people for %s days', (people, days, summary) => {
    expect(newKeySummary(people, days, NOW)).toBe(summary)
  })

  it.each([0, 1001, 2.5, NaN])('asks for a valid number instead of %s', (people) => {
    expect(newKeySummary(people, 7, NOW)).toBe('Diga quantas pessoas, de 1 a 1000.')
  })
})
