// UTC: a LEGACY_CUTOFF given as a bare date is that date's midnight in UTC.
const cutoffDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short', timeZone: 'UTC' })

export interface LegacySection {
  canCreate: boolean
  note: string
}

/** The v1 tokens section; null hides it. `cutoff` is the server's LEGACY_CUTOFF, null when unset or unknown. */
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
      canCreate: true,
      note: 'Para quem ainda usa o app antigo. Valem até a data de corte do servidor; o app avisa para criar uma conta.',
    }
  }
  const at = new Date(cutoff)
  if (at.getTime() <= now.getTime()) {
    return {
      canCreate: false,
      note: `Não valem mais desde ${cutoffDate.format(at)}: o servidor recusa esses tokens. Exclua os que sobraram.`,
    }
  }
  return {
    canCreate: true,
    note: `Para quem ainda usa o app antigo. Valem até ${cutoffDate.format(at)}; o app avisa para criar uma conta.`,
  }
}
