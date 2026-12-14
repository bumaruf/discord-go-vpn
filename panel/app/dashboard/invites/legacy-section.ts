// UTC: a LEGACY_CUTOFF given as a bare date is that date's midnight in UTC.
const cutoffDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeZone: 'UTC' })

export interface LegacySection {
  /** False once the server refuses v1 tokens: nothing to create or reactivate. */
  working: boolean
  note: string
}

/** The v1 tokens section; null hides it. `cutoff` is the server's LEGACY_CUTOFF, null when unset or unknown (then the server's own refusal shows). */
export function legacySection({
  count,
  cutoff,
  now,
}: {
  count: number
  cutoff: string | null
  now: Date
}): LegacySection | null {
  if (count === 0) return null
  if (!cutoff) {
    return {
      working: true,
      note: 'Para quem ainda usa o app antigo. Valem até a data de corte do servidor; o app avisa para criar uma conta.',
    }
  }
  const at = new Date(cutoff)
  if (at.getTime() <= now.getTime()) {
    return {
      working: false,
      note: `Não valem mais desde ${cutoffDate.format(at)}: o servidor recusa esses tokens. Exclua os que sobraram.`,
    }
  }
  return {
    working: true,
    note: `Para quem ainda usa o app antigo. Valem até ${cutoffDate.format(at)}; o app avisa para criar uma conta.`,
  }
}
