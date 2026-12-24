'use client'

import { UNNAMED_DEVICE } from '@/lib/device-name'
import { usePathname, useSearchParams } from 'next/navigation'
import { useMemo, useRef, useState } from 'react'
import { useLiveState } from '@/components/live-provider'
import { PeriodSelect } from '@/components/period-select'
import { Avatar } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Notice } from '@/components/ui/notice'
import { Section } from '@/components/ui/section'
import { Sheet } from '@/components/ui/sheet'
import { StatusDot } from '@/components/ui/status-dot'
import { accountViews, type AccountDirectory } from '@/lib/account-view'
import type { UsageFromDatabase } from '@/lib/usage'
import { USAGE_PERIOD_DAYS, type UsagePeriod } from '@/lib/usage-period'
import { DEVICE_PARAM } from '../../routes'
import { suspendAccount } from '../actions'
import { unblockDevice } from '../device/actions'
import { DeviceDetail } from '../device/device-detail'
import { roomName } from '../room-name'
import { UsageChart } from '../usage-chart'
import { lastDays, sumUsage } from '../usage-sums'
import { useAction } from '@/hooks/use-action'
import { AccountFacts } from './account-facts'
import { AccountHistory } from './account-history'
import { connectionProblem, statusLine, type ConnectionProblem } from './connection-problem'
import { DevicesTable } from './devices-table'
import type { AccountKey, HistoryEvent } from './history'
import { RoomsTable } from './rooms-table'
import { SuspendDialog } from './suspend-dialog'

export function AccountDetail({
  directory,
  accessKey,
  history,
  olderHistory,
  usage,
  period,
  isSelf,
}: {
  /** Of this account alone. */
  directory: AccountDirectory
  accessKey: AccountKey
  /** `null` when the database didn't answer. */
  history: HistoryEvent[] | null
  /** There are actions before the ones in `history`. */
  olderHistory: boolean
  /** By device id, at least 30 days of each. */
  usage: Record<string, UsageFromDatabase>
  period: UsagePeriod
  isSelf: boolean
}) {
  const { snapshot } = useLiveState()
  const pathname = usePathname()
  const params = useSearchParams()
  const heading = useRef<HTMLHeadingElement>(null)

  const account = useMemo(
    () => accountViews(directory, snapshot.peers)[0],
    [directory, snapshot.peers],
  )
  const problem = connectionProblem(account, history)
  const nameInRooms = roomName(account.nickname)

  const opened = account.devices.find((device) => device.id === params.get(DEVICE_PARAM))
  // Kept while the drawer slides out, when the address no longer names it.
  const [lastOpened, setLastOpened] = useState(opened?.id)
  if (opened && opened.id !== lastOpened) setLastOpened(opened.id)
  const drawn = opened ?? account.devices.find((device) => device.id === lastOpened)

  const inPeriod = (summary: UsageFromDatabase) =>
    summary && period !== 'all' ? lastDays(summary, USAGE_PERIOD_DAYS[period]) : summary

  function addressWith(deviceId: string | null) {
    const query = new URLSearchParams(params)
    if (deviceId) query.set(DEVICE_PARAM, deviceId)
    else query.delete(DEVICE_PARAM)
    return query.size > 0 ? `${pathname}?${query}` : pathname
  }
  const openDevice = (id: string) => window.history.pushState(null, '', addressWith(id))
  const closeDevice = () => window.history.replaceState(null, '', addressWith(null))

  return (
    <>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-3">
        <Avatar name={account.name} tone={account.tone} self={isSelf} size="lg" />
        <div className="flex min-w-0 flex-[1_1_240px] flex-col">
          <h1
            ref={heading}
            tabIndex={-1}
            className="truncate text-[22px]/7 font-semibold tracking-tight outline-none"
          >
            {account.name}
          </h1>
          <p className="text-[13px] wrap-anywhere text-muted-foreground">
            {account.nickname ? account.email : 'Ainda sem apelido'}
            {nameInRooms ? (
              <>
                {' · '}
                <span className="font-mono">{nameInRooms}</span>
              </>
            ) : null}
          </p>
        </div>
        {isSelf || account.suspended ? null : (
          <SuspendDialog
            account={account}
            onOpenDevice={openDevice}
            onSuspended={() => heading.current?.focus()}
          />
        )}
      </div>

      <p className="-mt-2 flex items-center gap-2 text-[13px]">
        <StatusDot tone={account.tone} />
        {statusLine(account)}
      </p>

      {problem ? (
        <ProblemNotice
          problem={problem}
          accountId={account.id}
          onFixed={() => heading.current?.focus()}
        />
      ) : null}

      <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1.75fr)_minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col gap-6">
          <Section title="Dispositivos">
            <DevicesTable devices={account.devices} usage={usage} onOpen={openDevice} />
          </Section>
          <Section title="Salas">
            <RoomsTable rooms={account.rooms} known={directory.rooms !== null} />
          </Section>
          <Section title="Histórico">
            <AccountHistory
              events={history}
              older={olderHistory}
              accessKey={accessKey}
              createdAt={account.createdAt}
            />
          </Section>
        </div>
        <div className="flex min-w-0 flex-col gap-6">
          <Section title="Consumo" aside={<PeriodSelect />}>
            <Card className="px-4">
              <UsageChart usage={inPeriod(sumUsage(Object.values(usage)))} period={period} />
            </Card>
          </Section>
          <Section title="Conta">
            <AccountFacts account={account} accessKey={accessKey} isSelf={isSelf} />
          </Section>
        </div>
      </div>

      <Sheet open={opened !== undefined} onOpenChange={(open) => (open ? null : closeDevice())}>
        {drawn ? (
          <DeviceDetail
            key={drawn.id}
            device={drawn}
            account={account}
            usage={inPeriod(usage[drawn.id] ?? null)}
            period={period}
          />
        ) : null}
      </Sheet>
    </>
  )
}

function ProblemNotice({
  problem,
  accountId,
  onFixed,
}: {
  problem: ConnectionProblem
  accountId: string
  /** Takes the focus, since the button leaves the page with the problem. */
  onFixed: () => void
}) {
  const { pending, run } = useAction()

  return (
    <Notice
      tone={problem.tone}
      title={problem.title}
      action={
        problem.fix === 'reactivate' ? (
          <Button
            disabled={pending}
            onClick={() => run(() => suspendAccount(accountId, false), onFixed)}
          >
            {pending ? 'Reativando…' : 'Reativar conta'}
          </Button>
        ) : (
          <div className="flex max-w-full flex-wrap gap-2">
            {problem.fix.map((device) => (
              <Button
                key={device.id}
                className="max-w-full"
                disabled={pending}
                onClick={() => run(() => unblockDevice(device.id), onFixed)}
              >
                <span className="truncate">Desbloquear {device.name || UNNAMED_DEVICE}</span>
              </Button>
            ))}
          </div>
        )
      }
    >
      {problem.description}
    </Notice>
  )
}
