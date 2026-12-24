'use client'

import { formatTime } from '@/lib/dates'
import { Plus } from 'lucide-react'
import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useEffect, useMemo, useReducer, useRef, useState } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Button } from '@/components/ui/button'
import { Notice } from '@/components/ui/notice'
import { StatusDot } from '@/components/ui/status-dot'
import type { LiveState } from '@/hooks/use-live'
import { accountViews, type AccountDirectory } from '@/lib/account-view'
import { formatSince } from '@/lib/format'
import type { OverviewResponse } from '@/lib/overview'
import type { AccountUsage, UsageFromDatabase } from '@/lib/usage'
import type { UsagePeriod } from '@/lib/usage-period'
import { ROUTES } from '../routes'
import { Capacity } from './capacity'
import { ConnectedAccounts, ConnectedDevices } from './connected'
import { LastMinute } from './last-minute'
import { RecentActions, type RecentAction } from './recent-actions'
import { overviewHeadline, overviewNotices, type OverviewNotice, type ServerState } from './rules'
import { ServerUsage } from './server-usage'

export function Overview({
  selfId,
  directory,
  month,
  quotaBytes,
  counts,
  actions,
  period,
  usage,
  accountUsage,
}: {
  selfId?: string
  directory: AccountDirectory | null
  month: UsageFromDatabase
  quotaBytes: number | null
  counts: OverviewResponse | null
  actions: RecentAction[] | null
  period: UsagePeriod
  usage: UsageFromDatabase
  accountUsage: AccountUsage[] | null
}) {
  const live = useLiveState()
  const { snapshot } = live
  const link = linkState(live)
  const down = link === 'down'
  useSecondsWhile(down)
  useRefreshOnReconnect(link)

  const connected = useMemo(
    () => directory && accountViews(directory, snapshot.peers).filter((a) => a.connected),
    [directory, snapshot.peers],
  )

  const { generated_at: generatedAt } = snapshot
  const lastSnapshotAt = generatedAt ? formatTime(generatedAt) : null
  const state: ServerState = {
    link,
    silentFor: down && generatedAt ? formatSince(generatedAt) : null,
    lastSnapshotAt,
    databaseAnswers: directory !== null && month !== null,
    connectedAccounts: connected && connected.length,
    connectedDevices: snapshot.online,
    // The server refuses by leases, and a device keeps one for a while after it goes silent.
    tunnels: { used: snapshot.active, limit: snapshot.limit },
    monthTraffic:
      month && quotaBytes ? { used: month.totalRx + month.totalTx, limit: quotaBytes } : null,
  }
  const headline = overviewHeadline(state)
  const notices = overviewNotices(state)
  const staleAt = down ? lastSnapshotAt : null

  return (
    <>
      <div className="flex min-h-10 flex-wrap items-center gap-x-4 gap-y-3">
        <div className="flex min-w-0 flex-[1_1_300px] items-center gap-3">
          <StatusDot tone={headline.tone} />
          <h1 className="text-[22px]/7 font-semibold tracking-tight tabular-nums">
            {headline.text}
          </h1>
        </div>
        <NewAccessKey disabled={down} />
      </div>

      {notices.length > 0 ? (
        <div className="flex flex-col gap-2">
          {notices.map(({ kind, tone, title, text }) => (
            <Notice key={kind} tone={tone} title={title} action={<NoticeAction kind={kind} />}>
              {text}
            </Notice>
          ))}
        </div>
      ) : null}

      <Capacity
        waiting={!generatedAt}
        connectedDevices={snapshot.online}
        tunnels={state.tunnels}
        month={month}
        quotaBytes={quotaBytes}
        counts={counts}
      />

      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1.75fr)_minmax(0,1fr)]">
        {connected && directory ? (
          <ConnectedAccounts
            accounts={connected}
            total={directory.accounts.length}
            roomsKnown={directory.rooms !== null}
            selfId={selfId}
            staleAt={staleAt}
            down={down}
          />
        ) : (
          <ConnectedDevices peers={snapshot.peers} link={link} staleAt={staleAt} />
        )}
        <div className="flex min-w-0 flex-col gap-6">
          <LastMinute live={live} link={link} />
          <RecentActions actions={actions} />
        </div>
      </div>

      <ServerUsage
        period={period}
        usage={usage}
        accountUsage={accountUsage}
        accounts={directory?.accounts ?? []}
        down={down}
      />
    </>
  )
}

function linkState({ source, snapshot }: LiveState): ServerState['link'] {
  if (source === 'offline') return 'down'
  // A short reconnection keeps the last snapshot, which is still true.
  return snapshot.generated_at ? 'live' : 'waiting'
}

/** Without snapshots nothing else renders again, and the time since the last one has to grow. */
function useSecondsWhile(active: boolean) {
  const [, tick] = useReducer((n: number) => n + 1, 0)
  useEffect(() => {
    if (!active) return
    const timer = setInterval(tick, 1000)
    return () => clearInterval(timer)
  }, [active])
}

/** What the page read while the server was silent is missing or old. */
function useRefreshOnReconnect(link: ServerState['link']) {
  const router = useRouter()
  const wasDown = useRef(false)
  useEffect(() => {
    if (link === 'live' && wasDown.current) router.refresh()
    wasDown.current = link === 'down'
  }, [link, router])
}

function NewAccessKey({ disabled }: { disabled: boolean }) {
  const content = (
    <>
      <Plus aria-hidden />
      Nova chave de acesso
    </>
  )
  if (disabled) return <Button disabled>{content}</Button>
  return (
    <Button asChild>
      <Link href={`${ROUTES.invites.href}?new=1`}>{content}</Link>
    </Button>
  )
}

function NoticeAction({ kind }: { kind: OverviewNotice['kind'] }) {
  const { retry } = useLiveState()
  const router = useRouter()

  switch (kind) {
    case 'server':
      return <RetryButton onRetry={retry} />
    case 'database':
      return <RetryButton onRetry={router.refresh} />
    case 'tunnels':
      return (
        <Button variant="outline" asChild>
          <Link href={ROUTES.accounts.href}>Ver quem está usando</Link>
        </Button>
      )
    case 'quota':
      return null
  }
}

const RETRY_FEEDBACK_MS = 1500

/** A try that fails changes nothing on the page, so the button itself shows that it happened. */
function RetryButton({ onRetry }: { onRetry: () => void }) {
  const [trying, setTrying] = useState(false)

  useEffect(() => {
    if (!trying) return
    const timer = setTimeout(() => setTrying(false), RETRY_FEEDBACK_MS)
    return () => clearTimeout(timer)
  }, [trying])

  return (
    <Button
      aria-disabled={trying}
      className="aria-disabled:opacity-50"
      onClick={() => {
        if (trying) return
        setTrying(true)
        onRetry()
      }}
    >
      {trying ? 'Tentando…' : 'Tentar agora'}
    </Button>
  )
}
