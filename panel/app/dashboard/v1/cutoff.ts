// UTC: a LEGACY_CUTOFF given as a bare date is that date's midnight in UTC.
const cutoffDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'long', timeZone: 'UTC' })
const DAY_MS = 24 * 60 * 60 * 1000

export interface CutoffView {
  /** False once the server refuses v1 tokens: nothing to create or reactivate. */
  working: boolean
  label: string
  headline: string
  note: string
}

/** `cutoff` is the server's LEGACY_CUTOFF: `null` when unset, `undefined` when it didn't answer. */
export function cutoffView(cutoff: string | null | undefined, now: Date): CutoffView {
  if (cutoff === undefined) {
    return {
      working: true,
      label: 'Prazo dos tokens',
      headline: 'Não informado',
      note: 'O servidor não informou a data. Recarregue a página para tentar de novo.',
    }
  }
  if (cutoff === null) {
    return {
      working: true,
      label: 'Prazo dos tokens',
      headline: 'Sem data definida',
      note: 'Os tokens valem até o servidor receber uma data de corte.',
    }
  }

  const at = new Date(cutoff)
  const headline = cutoffDate.format(at)
  const days = Math.ceil((at.getTime() - now.getTime()) / DAY_MS)
  if (days <= 0) {
    return {
      working: false,
      label: 'Os tokens deixaram de valer em',
      headline,
      note: 'O servidor recusa quem tenta entrar com um token.',
    }
  }
  return {
    working: true,
    label: 'Os tokens valem até',
    headline,
    note: `${days === 1 ? 'Falta 1 dia' : `Faltam ${days} dias`}. O app antigo avisa para criar uma conta.`,
  }
}
