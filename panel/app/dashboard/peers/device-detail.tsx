import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { PeriodSelect, useUsagePeriod } from '@/components/period-select'
import { SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { StatusDot } from '@/components/ui/status-dot'
import type { ReactNode } from 'react'
import { formatSince, formatVolume } from '@/lib/format'
import { usagePeriodPhrase } from '@/lib/usage-period'
import { cn } from '@/lib/utils'
import { DeviceActions } from './device-actions'
import { deviceName } from './device-name'
import { scopeOf } from './device-scope'
import { SCOPE_TEXTS } from './device-scope-texts'
import { DeviceUsageHistory } from './device-usage-history'
import { deviceTone, type ListedDevice } from './listed-devices'
import { OriginIp } from './origin-ip'

/** The side panel's content, opened over the list. */
export function DeviceDetail({ device, ownerLabel }: { device: ListedDevice; ownerLabel: string }) {
  const peer = device.peer
  const rx = peer && formatVolume(peer.rx_bytes)
  const tx = peer && formatVolume(peer.tx_bytes)
  const period = useUsagePeriod()

  return (
    <>
      <SheetHeader className="gap-3 border-b pr-12">
        <div className="flex min-w-0 flex-col gap-1">
          <SheetTitle className="truncate text-xl font-semibold tracking-tight">
            {deviceName(device)}
          </SheetTitle>
          <SheetDescription className="inline-flex items-center gap-2">
            <StatusDot tone={deviceTone(device)} />
            {device.blockedAt
              ? `Bloqueado ${formatSince(device.blockedAt)}, visto ${formatSince(device.lastSeenAt)}`
              : peer?.online
                ? `Conectado, último handshake ${formatSince(peer.last_handshake)}`
                : `Desconectado, visto ${formatSince(device.lastSeenAt)}`}
          </SheetDescription>
        </div>
        <PeriodSelect />
      </SheetHeader>

      <div className="flex flex-col gap-4 overflow-y-auto px-4 py-4 *:shrink-0">
        <Card>
          <CardHeader>
            <CardTitle>Conexão</CardTitle>
          </CardHeader>
          <CardContent>
            <dl className="grid gap-x-6 gap-y-5 sm:grid-cols-2">
              <DetailItem label={SCOPE_TEXTS[scopeOf(device)].owner} value={ownerLabel} />
              <DetailItem
                label="Origem"
                value={<OriginIp ip={device.originIp} masked={device.origin} />}
              />
              <DetailItem label="Primeiro acesso" value={formatSince(device.firstSeenAt)} />
              <DetailItem label="Conexões" value={device.accessCount?.toString() ?? '—'} />

              {peer ? (
                <>
                  <DetailItem label="IP interno" value={peer.ip} mono />
                  <DetailItem label="Recebido do peer" value={`${rx!.value} ${rx!.unit}`} />
                  <DetailItem label="Enviado ao peer" value={`${tx!.value} ${tx!.unit}`} />
                  <DetailItem label="Chave pública" value={peer.key} mono wide />
                </>
              ) : null}
            </dl>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Consumo diário</CardTitle>
            <CardDescription>Este dispositivo, {usagePeriodPhrase(period)}</CardDescription>
          </CardHeader>
          <CardContent>
            <DeviceUsageHistory
              key={`${device.id} ${period}`}
              deviceId={device.deviceId}
              period={period}
            />
          </CardContent>
        </Card>

        <DeviceActions device={device} />
      </div>
    </>
  )
}

function DetailItem({
  label,
  value,
  mono,
  wide,
}: {
  label: string
  value: ReactNode
  mono?: boolean
  wide?: boolean
}) {
  return (
    <div className={cn('flex min-w-0 flex-col gap-1', wide && 'sm:col-span-2')}>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className={cn('text-sm break-all', mono && 'font-mono text-xs leading-5')}>{value}</dd>
    </div>
  )
}
