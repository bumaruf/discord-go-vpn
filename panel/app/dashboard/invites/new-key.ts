import { dayMonth } from '@/lib/dates'

export const MAX_LABEL_LENGTH = 60
export const MAX_PEOPLE = 1000

/** What the form sends for a key without a limit, so a blank number is never read as one. */
export const UNLIMITED_PEOPLE = 'unlimited'

/** 0 is a key that never expires. */
export const VALIDITY_DAYS = [1, 7, 30, 0] as const

const DAY_MS = 24 * 60 * 60 * 1000

/** `null` is no limit. */
export function isValidPeople(people: number | null): boolean {
  return people === null || (Number.isInteger(people) && people >= 1 && people <= MAX_PEOPLE)
}

export function expiryAfter(days: number, now: number): Date | null {
  return days === 0 ? null : new Date(now + days * DAY_MS)
}

/** What the key in the form will do, before it exists. */
export function newKeySummary(people: number | null, days: number, now: number): string {
  if (!isValidPeople(people)) return `Diga quantas pessoas, de 1 a ${MAX_PEOPLE}.`

  const who =
    people === null
      ? 'Quem tiver esta chave cria conta'
      : people === 1
        ? 'Uma pessoa cria conta com esta chave'
        : `Até ${people} pessoas criam conta com esta chave`
  const expires = expiryAfter(days, now)
  return `${who}, ${expires ? `até ${dayMonth.format(expires)}` : 'sem validade'}.`
}
