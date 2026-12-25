import { Section } from '@/components/ui/section'
import { ROUTES } from '../routes'
import { SectionLink } from './section-link'

export interface RecentAction {
  id: string
  sentence: string
  when: string
  ok: boolean
}

export function RecentActions({ actions }: { actions: RecentAction[] | null }) {
  return (
    <Section
      title="Últimas ações"
      aside={<SectionLink href={ROUTES.audit.href}>Ver auditoria</SectionLink>}
    >
      {actions && actions.length > 0 ? (
        <ul className="divide-y divide-hairline rounded-xl border bg-card">
          {actions.map(({ id, sentence, when, ok }) => (
            <li key={id} className="flex items-center gap-2 px-4 py-3">
              <span className="min-w-0 flex-1 text-[13px]/[18px] break-words">
                {sentence}
                {ok ? null : <span className="text-danger"> · não deu certo</span>}
              </span>
              <span className="shrink-0 text-xs text-muted-foreground">{when}</span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="rounded-xl border bg-card px-4 py-3 text-[13px] text-muted-foreground">
          {actions ? 'Nada foi feito no painel ainda.' : 'O banco não respondeu.'}
        </p>
      )}
    </Section>
  )
}
