import Link from 'next/link'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Notice } from '@/components/ui/notice'
import { PageHeader } from '@/components/ui/page-header'
import { Section } from '@/components/ui/section'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { listAccounts } from '@/lib/accounts'
import { readAudit, type AuditLogEntry } from '@/lib/audit'
import { auditNames, auditText, type AuditNames, type AuditText } from '@/lib/audit-text'
import { listDevices } from '@/lib/devices'
import { listRecentInvites } from '@/lib/invites'
import { requireAdminPage } from '@/lib/require-admin'
import { ROUTES } from '../routes'
import { AuditFilter } from './audit-filter'
import {
  auditHref,
  auditKindActions,
  BEFORE_PARAM,
  groupByDay,
  KIND_PARAM,
  parseAuditKind,
  parseBefore,
  previousSettings,
  type AuditDay,
  type AuditKind,
} from './audit-log'

export const dynamic = 'force-dynamic'

const PAGE_SIZE = 100

export default async function AuditPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>
}) {
  await requireAdminPage()
  const params = await searchParams
  const kind = parseAuditKind(params[KIND_PARAM])
  const before = parseBefore(params[BEFORE_PARAM])
  const [log, names] = await Promise.all([readLog(kind, before), readNames()])

  return (
    <>
      <PageHeader
        title={ROUTES.audit.title}
        description="O que cada administrador fez, inclusive o que não deu certo"
      />
      <AuditFilter kind={kind} />
      {log && names ? (
        <AuditLog kind={kind} before={before} log={log} names={names} />
      ) : (
        <Notice tone="error" title="O banco não respondeu">
          As ações continuam gravadas. Recarregue a página para tentar de novo.
        </Notice>
      )}
    </>
  )
}

interface Log {
  entries: AuditLogEntry[]
  hasOlder: boolean
  previous: Map<string, AuditLogEntry>
}

async function readLog(kind: AuditKind, before?: string): Promise<Log | null> {
  const found = await readAudit({ actions: auditKindActions(kind), before, limit: PAGE_SIZE + 1 })
  if (!found) return null

  const entries = found.slice(0, PAGE_SIZE)
  return {
    entries,
    hasOlder: found.length > PAGE_SIZE,
    previous: previousSettings([...entries, ...(await savesBefore(entries))]),
  }
}

/** The oldest save on the page changed one that is on an older page. */
async function savesBefore(entries: AuditLogEntry[]): Promise<AuditLogEntry[]> {
  const oldest = entries.findLast(({ action, ok }) => action === 'saveSettings' && ok)
  if (!oldest) return []
  // Without an answer the entry only loses its comparison.
  return (await readAudit({ actions: ['saveSettings'], before: oldest.id, limit: 20 })) ?? []
}

async function readNames(): Promise<AuditNames | null> {
  try {
    const [accounts, { devices }, invites] = await Promise.all([
      listAccounts(),
      listDevices(),
      listRecentInvites(),
    ])
    return auditNames(accounts, devices, invites)
  } catch (error) {
    console.error('failed to read the names of the audit log', error)
    return null
  }
}

function AuditLog({
  kind,
  before,
  log: { entries, hasOlder, previous },
  names,
}: {
  kind: AuditKind
  before?: string
  log: Log
  names: AuditNames
}) {
  return (
    <>
      {entries.length === 0 ? (
        <Empty className="border border-dashed">
          <EmptyHeader>
            <EmptyTitle>{before ? 'Nenhuma ação mais antiga' : 'Nenhuma ação ainda'}</EmptyTitle>
            <EmptyDescription>{emptyText(kind, before)}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        groupByDay(entries, new Date()).map((day) => (
          <Section key={day.title} title={day.title}>
            <DayTable day={day} names={names} previous={previous} />
          </Section>
        ))
      )}
      {before || hasOlder ? (
        <nav aria-label="Páginas da auditoria" className="flex flex-wrap items-center gap-2">
          {before ? (
            <Button asChild variant="outline">
              <Link href={auditHref(kind)}>Ver mais recentes</Link>
            </Button>
          ) : null}
          {hasOlder ? (
            <Button asChild variant="outline">
              <Link href={auditHref(kind, entries.at(-1)?.id)}>Ver mais antigas</Link>
            </Button>
          ) : entries.length > 0 ? (
            <p className="px-1 text-[13px] text-muted-foreground">Não há ações mais antigas.</p>
          ) : null}
        </nav>
      ) : null}
    </>
  )
}

function emptyText(kind: AuditKind, before?: string): string {
  if (before) return 'Você chegou ao começo da auditoria.'
  return kind === 'all'
    ? 'O que os administradores fizerem no painel aparece aqui.'
    : 'Nada deste tipo foi feito no painel.'
}

function DayTable({
  day,
  names,
  previous,
}: {
  day: AuditDay
  names: AuditNames
  previous: Log['previous']
}) {
  return (
    <Table aria-label={day.title}>
      <TableHeader>
        <TableRow>
          <TableHead className="w-[9%] max-sm:w-[68px]">Hora</TableHead>
          <TableHead className="w-[40%] max-sm:w-[46%]">Ação</TableHead>
          <TableHead className="w-[13%] max-sm:hidden">Quem</TableHead>
          <TableHead className="w-[38%] max-sm:w-auto">Resultado</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {day.entries.map((entry) => {
          const text = auditText(entry, names, previous.get(entry.id))
          return (
            <TableRow key={entry.id}>
              <TableCell className="tabular-nums">{entry.time}</TableCell>
              <TableCell className="wrap-anywhere">
                <span className="block">{text.action}</span>
                {text.target ? <span className="block font-medium">{text.target}</span> : null}
              </TableCell>
              <TableCell className="wrap-anywhere max-sm:hidden">
                {names.accounts[entry.actorId] ?? 'conta removida'}
              </TableCell>
              <TableCell className="wrap-anywhere">
                <Result ok={entry.ok} text={text.result} />
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}

function Result({ ok, text }: { ok: boolean; text: AuditText['result'] }) {
  if (ok) return text ?? <span className="text-faint">—</span>
  return (
    <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
      <Badge variant="destructive">Não aplicou</Badge>
      {text ? <span className="text-muted-foreground">{text}</span> : null}
    </span>
  )
}
