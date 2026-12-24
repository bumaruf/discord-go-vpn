import type { ReactNode } from 'react'
import { Card } from '@/components/ui/card'
import { formatMoment } from '@/lib/dates'
import { creationText, type AccountKey, type HistoryEvent } from './history'

export function AccountHistory({
  events,
  accessKey,
  createdAt,
}: {
  events: HistoryEvent[] | null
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
