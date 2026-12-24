import { ArrowDown, ArrowUp } from 'lucide-react'
import Link from 'next/link'
import type { ReactNode } from 'react'
import { Avatar } from '@/components/ui/avatar'
import { Section } from '@/components/ui/section'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { AccountView } from '@/lib/account-view'
import { deviceName } from '@/lib/device-name'
import { formatRate } from '@/lib/format'
import type { LivePeer } from '@/lib/live-snapshot'
import { cn } from '@/lib/utils'
import { accountHref, ROUTES } from '../routes'
import type { ServerState } from './rules'
import { SectionLink } from './section-link'

const LISTED = 6

const DIMMED = '[&_tbody_td>*]:opacity-55'

export function ConnectedAccounts({
  accounts,
  total,
  roomsKnown,
  selfId,
  staleAt,
  down,
}: {
  accounts: AccountView[]
  /** Every account, connected or not. */
  total: number
  roomsKnown: boolean
  selfId?: string
  staleAt: string | null
  down: boolean
}) {
  const listed = [...accounts].sort(byTunnelThenName).slice(0, LISTED)

  return (
    <Section
      title={staleAt ? `Conectadas às ${staleAt}` : 'Conectadas agora'}
      aside={
        <SectionLink href={ROUTES.accounts.href}>
          {seeAllText(accounts.length, listed.length, total)}
        </SectionLink>
      }
    >
      {listed.length === 0 ? (
        <EmptyCard>Nenhuma conta conectada agora.</EmptyCard>
      ) : (
        <Table className={cn(down && DIMMED)}>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="w-[52%] max-sm:w-[66%]">Conta</TableHead>
              <TableHead className="w-[26%] max-sm:hidden">Salas</TableHead>
              <TableHead className="w-[22%] max-sm:w-[34%]">Tráfego</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {listed.map((account) => (
              <TableRow key={account.id} className="relative">
                <TableCell>
                  <Person
                    name={account.name}
                    detail={tunnelPhrase(account)}
                    href={accountHref(account.id)}
                    self={account.id === selfId}
                    down={down}
                  />
                </TableCell>
                <TableCell className="max-sm:hidden">
                  <span>{roomsKnown ? roomsPhrase(account) : '—'}</span>
                </TableCell>
                <TableCell>
                  <Rates peers={down ? [] : account.tunnels.flatMap(({ peer }) => peer ?? [])} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </Section>
  )
}

/** Without the database nobody can say whose a device is, but the stream still knows its name. */
export function ConnectedDevices({
  peers,
  link,
  staleAt,
}: {
  peers: LivePeer[]
  link: ServerState['link']
  staleAt: string | null
}) {
  const online = peers.filter((peer) => peer.online)
  const listed = online.slice(0, LISTED)
  const hidden = online.length - listed.length
  const down = link === 'down'

  return (
    <Section
      title={staleAt ? `No túnel às ${staleAt}` : 'No túnel agora'}
      aside={hidden > 0 ? <span className="text-xs">e mais {hidden}</span> : null}
    >
      {listed.length === 0 ? (
        <EmptyCard>
          {link === 'live'
            ? 'Nenhum dispositivo no túnel agora.'
            : 'A lista aparece quando o servidor responder.'}
        </EmptyCard>
      ) : (
        <Table className={cn(down && DIMMED)}>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="w-[66%]">Dispositivo</TableHead>
              <TableHead className="w-[34%]">Tráfego</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {listed.map((peer) => (
              <TableRow key={peer.id}>
                <TableCell>
                  <Person
                    name={deviceName({ name: peer.label, osUser: peer.os_user })}
                    detail="A conta aparece quando o banco responder"
                    down={down}
                  />
                </TableCell>
                <TableCell>
                  <Rates peers={down ? [] : [peer]} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </Section>
  )
}

/** The link covers the whole row, whose `relative` it is positioned against. */
function Person({
  name,
  detail,
  href,
  self = false,
  down,
}: {
  name: string
  detail: string
  href?: string
  self?: boolean
  down: boolean
}) {
  return (
    <div className="flex min-w-0 items-center gap-3">
      <Avatar name={name} self={self} tone={down ? 'offline' : 'online'} />
      <div className="flex min-w-0 flex-col">
        {href ? (
          <Link
            href={href}
            className="truncate text-sm font-medium outline-none after:absolute after:inset-0 hover:underline focus-visible:after:rounded-lg focus-visible:after:ring-2 focus-visible:after:ring-ring focus-visible:after:ring-inset"
          >
            {name}
          </Link>
        ) : (
          <span className="truncate text-sm font-medium">{name}</span>
        )}
        <span className="truncate text-xs text-muted-foreground">{detail}</span>
      </div>
    </div>
  )
}

function Rates({ peers }: { peers: LivePeer[] }) {
  if (peers.length === 0) return <span className="text-faint">—</span>
  const down = formatRate(peers.reduce((total, peer) => total + peer.down_bps, 0))
  const up = formatRate(peers.reduce((total, peer) => total + peer.up_bps, 0))
  return (
    <div className="flex flex-col font-mono text-xs whitespace-nowrap">
      <span className="flex items-center gap-1.5">
        <ArrowDown className="size-3 text-download" aria-hidden />
        <span className="sr-only">download</span>
        {down.value} {down.unit}
      </span>
      <span className="flex items-center gap-1.5">
        <ArrowUp className="size-3 text-upload" aria-hidden />
        <span className="sr-only">upload</span>
        {up.value} {up.unit}
      </span>
    </div>
  )
}

function EmptyCard({ children }: { children: ReactNode }) {
  return (
    <p className="rounded-xl border bg-card px-4 py-8 text-center text-[13px] text-muted-foreground">
      {children}
    </p>
  )
}

/** Not by traffic, which would shuffle the rows every second. */
function byTunnelThenName(a: AccountView, b: AccountView): number {
  return (
    Number(b.tunnels.length > 0) - Number(a.tunnels.length > 0) ||
    a.name.localeCompare(b.name, 'pt-BR')
  )
}

function tunnelPhrase({ tunnels }: AccountView): string {
  if (tunnels.length === 0) return 'Discord desligado'
  return tunnels.length === 1
    ? `Discord em ${deviceName(tunnels[0])}`
    : `Discord em ${tunnels.length} dispositivos`
}

function roomsPhrase({ rooms }: AccountView): string {
  const on = rooms.filter(({ member }) => member.online).length
  if (on === 0) return 'Salas desligadas'
  return on === 1 ? '1 sala ligada' : `${on} salas ligadas`
}

function seeAllText(connected: number, listed: number, total: number): string {
  if (connected > listed) return `Ver todas as ${connected} conectadas`
  return total > 1 ? `Ver todas as ${total} contas` : 'Ver contas'
}
