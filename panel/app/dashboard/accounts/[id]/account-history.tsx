import Link from 'next/link'
import type { ReactNode } from 'react'
import { Card } from '@/components/ui/card'
import { formatMoment } from '@/lib/dates'
import { ROUTES } from '../../routes'
import { creationText, type AccountKey, type HistoryEvent } from './history'

export function AccountHistory({
  events,
  older,
  accessKey,
  createdAt,
}: {
  events: HistoryEvent[] | null
  older: boolean
  accessKey: AccountKey
  createdAt: Date
}) {
  return (
    <Card className="py-0">
      <ul className="divide-y divide-hairline">
        {events === null ? (
          <li className="px-4 py-3 text-[13px] text-muted-foreground">
            O banco não respondeu sobre o que os administradores fizeram nesta conta.
          </li>
        ) : null}
        {events?.map((event) => (
          <Entry
            key={event.id}
            text={event.text}
            details={[event.actor, formatMoment(event.at), event.ok ? event.result : null]}
          >
            {event.ok ? null : (
              <span className="text-xs text-danger">
                Não deu certo{event.result ? `: ${event.result}` : ''}
              </span>
            )}
          </Entry>
        ))}
        {older ? (
          <li className="px-4 py-3 text-[13px] text-muted-foreground">
            As ações mais antigas estão na{' '}
            <Link href={ROUTES.audit.href} className="text-foreground underline underline-offset-3">
              {ROUTES.audit.title}
            </Link>
            .
          </li>
        ) : null}
        <Entry text={creationText(accessKey)} details={[formatMoment(createdAt.toISOString())]} />
      </ul>
    </Card>
  )
}

function Entry({
  text,
  details,
  children,
}: {
  text: string
  details: (string | null)[]
  children?: ReactNode
}) {
  return (
    <li className="flex flex-col gap-0.5 px-4 py-3">
      <span className="text-[13px] wrap-anywhere">{text}</span>
      <span className="text-xs text-muted-foreground">{details.filter(Boolean).join(' · ')}</span>
      {children}
    </li>
  )
}
