'use client'

import { ArrowDown, ArrowUp, Ban, type LucideIcon } from 'lucide-react'
import { useState } from 'react'
import { OriginIp } from '@/components/origin-ip'
import { PeriodSelect } from '@/components/period-select'
import { Button } from '@/components/ui/button'
import { InlineConfirm } from '@/components/ui/inline-confirm'
import { SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { StatusDot } from '@/components/ui/status-dot'
import type { AccountView } from '@/lib/account-view'
import { deviceName } from '@/lib/device-name'
import { formatRate, formatSince } from '@/lib/format'
import { deviceTone, type ListedDevice } from '@/lib/listed-devices'
import type { UsageFromDatabase } from '@/lib/usage'
import type { UsagePeriod } from '@/lib/usage-period'
import { cn } from '@/lib/utils'
import { formatDay, formatMoment, formatSeen } from '../dates'
import { Fact } from '../fact'
import { UsageChart } from '../usage-chart'
import { useAction } from '../use-action'
import { blockDevice, unblockDevice } from './actions'
import { blockConsequence } from './block-consequence'

/** The drawer over the account's page. */
export function DeviceDetail({
  device,
  account,
  usage,
  period,
}: {
  device: ListedDevice
  account: AccountView
  usage: UsageFromDatabase
  period: UsagePeriod
}) {
  const { pending, run } = useAction()
  const [confirming, setConfirming] = useState(false)
  const [cancelled, setCancelled] = useState(false)
  const { deviceId, peer } = device

  function cancel() {
    setConfirming(false)
    setCancelled(true)
  }

  return (
    <SheetContent className="gap-0">
      <SheetHeader className="border-b border-hairline py-4 pr-14 pl-5">
        <SheetTitle className="truncate font-semibold">{deviceName(device)}</SheetTitle>
      </SheetHeader>

      <div className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto p-5 *:shrink-0">
        <SheetDescription className="flex items-center gap-2 text-[13px] text-foreground">
          <StatusDot tone={deviceTone(device)} />
          {status(device)}
        </SheetDescription>

        {peer?.online ? (
          <div className="flex flex-wrap gap-2">
            <Rate icon={ArrowDown} label="download" bps={peer.down_bps} className="text-download" />
            <Rate icon={ArrowUp} label="upload" bps={peer.up_bps} className="text-upload" />
          </div>
        ) : null}

        <dl className="grid grid-cols-2 gap-x-4 gap-y-3.5">
          <Fact label="Primeiro acesso">
            {device.firstSeenAt ? formatDay(device.firstSeenAt) : '—'}
          </Fact>
          <Fact label="Conexões">{device.accessCount ?? '—'}</Fact>
          <Fact label="IP de origem">
            <OriginIp ip={device.originIp} masked={device.origin} className="text-[13px]" />
          </Fact>
          {peer ? (
            <Fact label="IP no túnel" mono>
              {peer.ip}
            </Fact>
          ) : null}
          <Fact label="Versão do Shade" mono>
            {device.appVersion ?? '—'}
          </Fact>
          {peer ? (
            <Fact label="Chave pública" mono wide>
              <span className="text-xs">{peer.key}</span>
            </Fact>
          ) : null}
        </dl>

        {deviceId ? (
          <div className="flex flex-col gap-3">
            <PeriodSelect refetch />
            <UsageChart usage={usage} period={period} />
          </div>
        ) : (
          <p className="text-[13px] text-muted-foreground">
            O banco não registrou este dispositivo, então ele não tem histórico e não pode ser
            bloqueado.
          </p>
        )}

        {deviceId && confirming ? (
          <InlineConfirm
            title={`Bloquear ${device.name || 'este dispositivo'}?`}
            confirmLabel={pending ? 'Bloqueando…' : 'Bloquear'}
            pending={pending}
            onCancel={cancel}
            onConfirm={() =>
              run(async () => {
                const result = await blockDevice(deviceId)
                cancel()
                return result
              })
            }
          >
            {blockConsequence({
              device,
              roomsOnline: account.roomsOnline,
              onlyDevice: account.devices.length === 1,
            })}
          </InlineConfirm>
        ) : null}
      </div>

      {deviceId && !confirming ? (
        <div className="flex flex-wrap items-center justify-end gap-2 border-t border-hairline px-5 py-3.5">
          <span className="min-w-0 flex-1 text-xs text-muted-foreground">
            {device.blockedAt
              ? 'Ele reconecta sozinho na próxima tentativa.'
              : 'Bloquear vale só para este dispositivo.'}
          </span>
          {device.blockedAt ? (
            <Button
              autoFocus={cancelled}
              disabled={pending}
              onClick={() => run(() => unblockDevice(deviceId))}
            >
              {pending ? 'Desbloqueando…' : 'Desbloquear dispositivo'}
            </Button>
          ) : (
            <Button variant="destructive" autoFocus={cancelled} onClick={() => setConfirming(true)}>
              <Ban aria-hidden />
              Bloquear dispositivo
            </Button>
          )}
        </div>
      ) : null}
    </SheetContent>
  )
}

function status(device: ListedDevice): string {
  if (device.blockedAt) return `Bloqueado ${formatMoment(device.blockedAt)}`
  return device.peer?.online
    ? `Conectado, último handshake ${formatSince(device.peer.last_handshake)}`
    : `Desconectado, visto ${formatSeen(device.lastSeenAt)}`
}

function Rate({
  icon: Icon,
  label,
  bps,
  className,
}: {
  icon: LucideIcon
  label: string
  bps: number
  className: string
}) {
  const { value, unit } = formatRate(bps)
  return (
    <span className="inline-flex h-7 items-center gap-1.5 rounded-full border bg-background px-2.5 font-mono text-xs whitespace-nowrap">
      <Icon className={cn('size-3.5', className)} aria-hidden />
      <span className="sr-only">{label}</span>
      {value} {unit}
    </span>
  )
}
