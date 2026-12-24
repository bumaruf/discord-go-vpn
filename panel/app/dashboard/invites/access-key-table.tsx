'use client'

import Link from 'next/link'
import { useTransition } from 'react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Meter } from '@/components/ui/meter'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { toastResult } from '@/lib/toast-result'
import { cn } from '@/lib/utils'
import { keyHref } from '../routes'
import { ACCESS_KEY_STATE_LABEL, peopleText, type AccessKeyRow } from './access-key-view'
import { reactivateInvite } from './actions'
import { CopyMessageButton } from './copy-button'

export function AccessKeyTable({
  keys,
  active = false,
}: {
  keys: AccessKeyRow[]
  active?: boolean
}) {
  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead className="w-[32%] max-sm:w-auto">Chave</TableHead>
          <TableHead className="w-[18%] max-sm:hidden">Pessoas</TableHead>
          <TableHead className="w-[17%] max-sm:hidden">Validade</TableHead>
          <TableHead className={cn('w-[13%]', active ? 'max-sm:hidden' : 'max-sm:w-24')}>
            Estado
          </TableHead>
          <TableHead className={cn('w-[20%]', active ? 'max-sm:w-[186px]' : 'max-sm:w-[108px]')}>
            <span className="sr-only">Ações</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {keys.map((key) => (
          <TableRow key={key.id}>
            <TableCell>
              <KeyLink accessKey={key} />
            </TableCell>
            <TableCell className="tabular-nums max-sm:hidden">
              <People accessKey={key} meter={active} />
            </TableCell>
            <TableCell className="tabular-nums max-sm:hidden">{key.expires}</TableCell>
            <TableCell className={cn(active && 'max-sm:hidden')}>
              <Badge variant={active ? 'success' : 'outline'}>
                {ACCESS_KEY_STATE_LABEL[key.state]}
              </Badge>
            </TableCell>
            <TableCell className="text-right">
              {active ? <CopyMessageButton accessKey={key} variant="outline" /> : null}
              {key.state === 'revoked' ? <ReactivateButton accessKey={key} /> : null}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

function KeyLink({ accessKey }: { accessKey: AccessKeyRow }) {
  const href = keyHref(accessKey.id)
  return (
    <Link
      href={href}
      prefetch={false}
      // The drawer needs nothing the page doesn't have, so it opens without asking the server.
      onNavigate={(event) => {
        event.preventDefault()
        window.history.pushState(null, '', href)
      }}
      className="group/key flex min-w-0 flex-col justify-center rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-ring max-sm:min-h-11"
    >
      <span className="truncate font-medium group-hover/key:underline">{accessKey.label}</span>
      <span className="truncate font-mono text-xs text-muted-foreground">{accessKey.code}</span>
    </Link>
  )
}

function People({ accessKey, meter }: { accessKey: AccessKeyRow; meter: boolean }) {
  const text = peopleText(accessKey)
  if (!meter || accessKey.maxSignups === null) return text
  return (
    <div className="flex max-w-[140px] flex-col gap-1.5">
      <span>{text}</span>
      <Meter
        label={`${text} pessoas criaram conta`}
        percent={(accessKey.signups / accessKey.maxSignups) * 100}
      />
    </div>
  )
}

function ReactivateButton({ accessKey }: { accessKey: AccessKeyRow }) {
  const [pending, startTransition] = useTransition()
  return (
    <Button
      variant="outline"
      disabled={pending}
      aria-label={`Reativar a chave ${accessKey.label}`}
      onClick={() => startTransition(async () => toastResult(await reactivateInvite(accessKey.id)))}
    >
      Reativar
    </Button>
  )
}
