import { Monitor } from 'lucide-react'
import { OriginIp } from '@/components/origin-ip'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { StatusDot } from '@/components/ui/status-dot'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { deviceName } from '@/lib/device-name'
import { deviceTone, type ListedDevice } from '@/lib/listed-devices'
import type { UsageFromDatabase } from '@/lib/usage'
import { formatMoment, formatSeen } from '@/lib/dates'
import { unblockDevice } from '../device/actions'
import { formatUsage } from '../format-usage'
import { lastDays } from '../usage-sums'
import { useAction } from '@/hooks/use-action'

export function DevicesTable({
  devices,
  usage,
  onOpen,
}: {
  devices: ListedDevice[]
  usage: Record<string, UsageFromDatabase>
  onOpen: (deviceId: string) => void
}) {
  const { pending, run } = useAction()

  if (devices.length === 0) {
    return (
      <Card className="px-4 text-[13px] text-muted-foreground">
        Nenhum dispositivo ainda. Um aparece quando a conta liga o túnel do Discord.
      </Card>
    )
  }

  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead className="sm:w-[38%]">Dispositivo</TableHead>
          <TableHead className="w-[25%] max-sm:hidden">Origem</TableHead>
          <TableHead className="w-[14%] max-sm:hidden">30 dias</TableHead>
          <TableHead className="w-[132px] sm:w-[23%]">
            <span className="sr-only">Ações</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {devices.map((device) => {
          const title = deviceName(device)
          const { deviceId } = device
          const summary = usage[device.id]
          const month = summary ? lastDays(summary, 30) : null
          return (
            <TableRow key={device.id}>
              <TableCell>
                <div className="flex min-w-0 items-center gap-3">
                  <Monitor className="size-[18px] shrink-0 text-muted-foreground" aria-hidden />
                  <div className="flex min-w-0 flex-col items-start">
                    <button
                      type="button"
                      onClick={() => onOpen(device.id)}
                      className="max-w-full truncate rounded-sm font-medium outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      {title}
                    </button>
                    <span className="flex max-w-full items-baseline gap-1.5 text-xs text-muted-foreground">
                      <StatusDot tone={deviceTone(device)} />
                      <span className="min-w-0 wrap-anywhere">
                        {state(device)} · {device.appVersion ?? '—'}
                      </span>
                    </span>
                  </div>
                </div>
              </TableCell>
              <TableCell className="max-sm:hidden">
                <OriginIp ip={device.originIp} masked={device.origin} />
              </TableCell>
              <TableCell className="tabular-nums max-sm:hidden">
                {formatUsage(month ? month.totalRx + month.totalTx : undefined)}
              </TableCell>
              <TableCell className="text-right">
                {device.blockedAt && deviceId ? (
                  <Button
                    variant="outline"
                    disabled={pending}
                    aria-label={`Desbloquear ${title}`}
                    onClick={() => run(() => unblockDevice(deviceId))}
                  >
                    Desbloquear
                  </Button>
                ) : (
                  <Button
                    variant="outline"
                    aria-label={`Detalhes de ${title}`}
                    onClick={() => onOpen(device.id)}
                  >
                    Detalhes
                  </Button>
                )}
              </TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}

function state(device: ListedDevice): string {
  if (device.blockedAt) return `Bloqueado ${formatMoment(device.blockedAt)}`
  if (device.peer?.online) return 'Discord no túnel'
  return `Visto ${formatSeen(device.lastSeenAt)}`
}
