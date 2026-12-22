'use client'

import { ArrowDown, ArrowUp, ChevronsUpDown, CircleAlert, MonitorOff, SearchX } from 'lucide-react'
import { useRouter, useSearchParams } from 'next/navigation'
import { Fragment, useEffect, useState } from 'react'
import { useLiveState } from '@/components/live-provider'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { PageHeader } from '@/components/ui/page-header'
import { Sheet, SheetContent } from '@/components/ui/sheet'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { Device } from '@/lib/devices'
import { cn } from '@/lib/utils'
import { ROUTES } from '../routes'
import { DeviceDetail } from './device-detail'
import {
  filterDevices,
  filtersToParams,
  INACTIVE_AFTER_DAYS,
  isInactive,
  parseFilters,
  sortDevices,
  type DeviceFilters,
  type SortKey,
} from './device-filters'
import { DeviceRow } from './device-row'
import { devicesInScope, linkedScope, type DeviceScope } from './device-scope'
import { SCOPE_TEXTS } from './device-scope-texts'
import { DeviceToolbar } from './device-toolbar'
import { groupByOwner, ownerLabel, type OwnerLabels } from './owner-groups'
import { countOnline, listedDevices, type ListedDevice } from './listed-devices'

const DEVICE_TABLE_HEADERS: { label: string; sort?: SortKey }[] = [
  { label: 'Dispositivo', sort: 'name' },
  { label: 'Origem' },
  { label: 'IP interno' },
  { label: 'Tráfego', sort: 'traffic' },
  { label: 'Sessão', sort: 'session' },
]

const devicesCount = (count: number) => `${count} ${count === 1 ? 'dispositivo' : 'dispositivos'}`

/** `devices` is `null` when the database didn't answer: only who is on the stream is left. */
export function DeviceList({
  scope,
  devices,
  labels,
}: {
  scope: DeviceScope
  devices: Device[] | null
  labels: OwnerLabels | null
}) {
  const { snapshot } = useLiveState()
  const params = useSearchParams()

  const texts = SCOPE_TEXTS[scope]
  const everyDevice = listedDevices(devices ?? [], snapshot.peers)
  const listed = devicesInScope(everyDevice, scope)
  const online = countOnline(listed)
  const selectedId = params.get('device')
  const selected = selectedId ? listed.find((device) => device.id === selectedId) : undefined
  // The panel keeps the last device while it slides out.
  const [shownId, setShownId] = useState(selectedId)
  if (selected && selectedId !== shownId) setShownId(selectedId)
  const opened = selected ?? listed.find((device) => device.id === shownId)

  const listParams = new URLSearchParams(params)
  listParams.delete('device')
  listParams.delete('peer')
  const withQuery = (query: URLSearchParams) =>
    query.size > 0 ? `${texts.href}?${query}` : texts.href

  const router = useRouter()
  const actualScope = linkedScope(params, everyDevice)
  const redirectTo =
    actualScope && actualScope !== scope ? `${SCOPE_TEXTS[actualScope].href}?${params}` : null
  useEffect(() => {
    if (redirectTo) router.replace(redirectTo)
  }, [router, redirectTo])

  const filters = parseFilters(params)
  // Only the query string changes, so the server isn't asked for the page again on each keystroke.
  // The device id lives in the query string, so a panel can be linked and the back button closes it.
  const openDevice = (href: string) => window.history.pushState(null, '', href)
  const closeDevice = () => window.history.pushState(null, '', withQuery(listParams))
  const setFilters = (next: DeviceFilters) =>
    window.history.replaceState(null, '', withQuery(filtersToParams(next, listParams)))
  const clearFilters = () =>
    setFilters({ ...filters, query: '', status: 'all', invites: [], group: false })
  const showInactive = () => setFilters({ ...filters, status: 'inactive' })

  // The stream's clock, so the list changes only when a snapshot arrives.
  const now = Date.parse(snapshot.generated_at) || undefined
  const inactive = listed.filter((device) => isInactive(device, now)).length
  const shown = sortDevices(filterDevices(listed, filters, labels, now), filters)
  const groups = filters.group
    ? groupByOwner(shown, labels)
    : [{ id: 'all', label: '', devices: shown }]

  const toggleSort = (sort: SortKey) =>
    setFilters({
      ...filters,
      sort,
      // Names read best from A, numbers from the largest.
      dir:
        filters.sort === sort
          ? filters.dir === 'asc'
            ? 'desc'
            : 'asc'
          : sort === 'name'
            ? 'asc'
            : 'desc',
    })

  const rows = (group: ListedDevice[]) =>
    group.map((device) => {
      const query = new URLSearchParams(listParams)
      query.set('device', device.id)
      const href = withQuery(query)
      return (
        <DeviceRow
          key={device.id}
          device={device}
          href={href}
          onOpen={() => openDevice(href)}
          invite={filters.group ? undefined : ownerLabel(device, labels)}
        />
      )
    })

  return (
    <>
      {scope === 'accounts' ? (
        <PageHeader
          title={ROUTES.peers.title}
          description={`${online} ${online === 1 ? 'conectado' : 'conectados'} agora, de ${devicesCount(listed.length)}.`}
        />
      ) : null}

      {devices === null ? (
        <Alert variant="destructive">
          <CircleAlert />
          <AlertTitle>O banco não respondeu</AlertTitle>
          <AlertDescription>
            A lista abaixo tem só quem está conectado agora, que vem do servidor. Os dispositivos
            desconectados e o histórico voltam quando o banco responder.
          </AlertDescription>
        </Alert>
      ) : null}

      {listed.length > 0 ? (
        <DeviceToolbar
          scope={scope}
          filters={filters}
          invites={groupByOwner(listed, labels).map((group) => ({
            id: group.id,
            label: group.label,
            count: group.devices.length,
          }))}
          shown={shown.length}
          total={listed.length}
          inactive={inactive}
          onChange={setFilters}
        />
      ) : null}

      <Card className="py-0 [&_td]:px-4 [&_th]:px-4">
        {listed.length === 0 ? (
          <Empty className="py-16">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <MonitorOff />
              </EmptyMedia>
              <EmptyTitle>Nenhum dispositivo por aqui</EmptyTitle>
              <EmptyDescription>{texts.empty}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : shown.length === 0 && listed.length === inactive && filters.status === 'all' ? (
          <Empty className="py-16">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <MonitorOff />
              </EmptyMedia>
              <EmptyTitle>Ninguém conectou nos últimos {INACTIVE_AFTER_DAYS} dias</EmptyTitle>
              <EmptyDescription>
                Os dispositivos que não conectam há mais tempo ficam em Inativos.
              </EmptyDescription>
            </EmptyHeader>
            <EmptyContent>
              <Button variant="outline" size="sm" onClick={showInactive}>
                Ver {inactive === 1 ? '1 inativo' : `${inactive} inativos`}
              </Button>
            </EmptyContent>
          </Empty>
        ) : shown.length === 0 ? (
          <Empty className="py-16">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <SearchX />
              </EmptyMedia>
              <EmptyTitle>Nenhum dispositivo encontrado</EmptyTitle>
              <EmptyDescription>
                Nenhum dispositivo combina com a busca e os filtros.
              </EmptyDescription>
            </EmptyHeader>
            <EmptyContent>
              <Button variant="outline" size="sm" onClick={clearFilters}>
                Limpar busca e filtros
              </Button>
            </EmptyContent>
          </Empty>
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                {DEVICE_TABLE_HEADERS.map(({ label, sort }) => (
                  <TableHead
                    key={label}
                    className="h-10 text-muted-foreground"
                    aria-sort={
                      sort && filters.sort === sort
                        ? filters.dir === 'asc'
                          ? 'ascending'
                          : 'descending'
                        : undefined
                    }
                  >
                    {sort ? (
                      <button
                        type="button"
                        onClick={() => toggleSort(sort)}
                        className="-mx-1 inline-flex items-center gap-1 rounded px-1 hover:text-foreground"
                      >
                        {label}
                        <SortIcon active={filters.sort === sort} dir={filters.dir} />
                      </button>
                    ) : (
                      label
                    )}
                  </TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {groups.map((group) => (
                <Fragment key={group.id}>
                  {filters.group ? (
                    <TableRow className="bg-muted/40 hover:bg-muted/40">
                      <TableCell
                        colSpan={DEVICE_TABLE_HEADERS.length}
                        className={cn(
                          'py-2 text-xs font-medium',
                          group.id === '' && 'font-normal text-muted-foreground',
                        )}
                      >
                        {group.label}
                        <span className="ml-2 font-normal text-muted-foreground tabular-nums">
                          {devicesCount(group.devices.length)}
                        </span>
                      </TableCell>
                    </TableRow>
                  ) : null}
                  {rows(group.devices)}
                </Fragment>
              ))}
            </TableBody>
          </Table>
        )}
      </Card>

      <Sheet
        open={selected !== undefined}
        onOpenChange={(open) => {
          if (!open) closeDevice()
        }}
      >
        <SheetContent className="w-full gap-0 sm:max-w-2xl">
          {opened ? <DeviceDetail device={opened} ownerLabel={ownerLabel(opened, labels)} /> : null}
        </SheetContent>
      </Sheet>
    </>
  )
}

function SortIcon({ active, dir }: { active: boolean; dir: DeviceFilters['dir'] }) {
  const Icon = !active ? ChevronsUpDown : dir === 'asc' ? ArrowUp : ArrowDown
  return <Icon className={cn('size-3.5', !active && 'opacity-50')} aria-hidden />
}
