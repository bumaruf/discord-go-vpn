'use client'

import { Monitor } from 'lucide-react'
import { useLiveState } from '@/components/live-provider'
import { Card } from '@/components/ui/card'
import { Section } from '@/components/ui/section'
import { StatusDot } from '@/components/ui/status-dot'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { TrafficPair } from '@/components/ui/traffic-pair'
import { deviceName } from '@/lib/device-name'
import { formatRate } from '@/lib/format'
import type { LiveSource } from '@/lib/live-snapshot'

const NOBODY: Record<LiveSource, string> = {
  live: 'Ninguém usa o túnel do Discord agora.',
  connecting: 'Conectando ao servidor…',
  offline: 'O servidor também não respondeu.',
}

/** Who is on the Discord tunnel, straight from the stream: all that is known without the database. */
export function ConnectedDevices() {
  const { snapshot, source } = useLiveState()
  const peers = snapshot.peers
    .filter((peer) => peer.online)
    .map((peer) => ({ ...peer, title: deviceName({ name: peer.label, osUser: peer.os_user }) }))
    .sort((a, b) => a.title.localeCompare(b.title, 'pt-BR'))

  return (
    <Section title="Dispositivos conectados agora">
      {peers.length === 0 ? (
        <Card className="px-4 text-[13px] text-muted-foreground">{NOBODY[source]}</Card>
      ) : (
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className="sm:w-[44%]">Dispositivo</TableHead>
              <TableHead className="w-[30%] max-sm:hidden">IP no túnel</TableHead>
              <TableHead className="w-[116px] sm:w-[26%]">Tráfego</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {peers.map((peer) => (
              <TableRow key={peer.id}>
                <TableCell>
                  <div className="flex min-w-0 items-center gap-3">
                    <Monitor className="size-[18px] shrink-0 text-muted-foreground" aria-hidden />
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate font-medium">{peer.title}</span>
                      <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
                        <StatusDot tone="online" />
                        Conectado
                      </span>
                    </div>
                  </div>
                </TableCell>
                <TableCell className="font-mono max-sm:hidden">{peer.ip}</TableCell>
                <TableCell>
                  <TrafficPair
                    stacked
                    down={formatRate(peer.down_bps)}
                    up={formatRate(peer.up_bps)}
                    className="font-mono text-xs"
                  />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </Section>
  )
}
