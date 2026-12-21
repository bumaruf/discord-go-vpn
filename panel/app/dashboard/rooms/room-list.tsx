'use client'

import { DoorOpen, Trash2 } from 'lucide-react'
import { useState, useTransition } from 'react'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { PageHeader } from '@/components/ui/page-header'
import { StatusDot, type StatusTone } from '@/components/ui/status-dot'
import { toastResult } from '@/lib/toast-result'
import { ROUTES } from '../routes'
import { deleteRoom } from './actions'
import { countOnline, MEMBER_STATUS_LABEL, type MemberStatus } from './member-status'

const STATUS_TONE: Record<MemberStatus, StatusTone> = {
  online: 'online',
  switched_off: 'idle',
  offline: 'offline',
}

export interface RoomCard {
  id: string
  name: string
  code: string
  subnet: string
  maxMembers: number
  createdAt: string
  members: {
    accountId: string
    nickname: string
    address: string
    owner: boolean
    status: MemberStatus
  }[]
}

export function RoomList({ rooms }: { rooms: RoomCard[] }) {
  const [pending, startTransition] = useTransition()
  const [deleting, setDeleting] = useState<RoomCard | null>(null)
  const online = rooms.reduce((n, room) => n + countOnline(room.members), 0)

  return (
    <>
      <PageHeader
        title={ROUTES.rooms.title}
        description={`${rooms.length} ${rooms.length === 1 ? 'sala' : 'salas'}, ${online} ${online === 1 ? 'pessoa conectada' : 'pessoas conectadas'}. Quem está numa sala só alcança quem está na mesma.`}
      />

      {rooms.length === 0 ? (
        <Card>
          <Empty className="py-16">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <DoorOpen />
              </EmptyMedia>
              <EmptyTitle>Nenhuma sala ainda</EmptyTitle>
              <EmptyDescription>As salas são criadas pelas pessoas, no app.</EmptyDescription>
            </EmptyHeader>
          </Empty>
        </Card>
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {rooms.map((room) => {
            const here = countOnline(room.members)
            return (
              <Card key={room.id}>
                <CardHeader className="flex flex-row items-start justify-between gap-2">
                  <div className="flex min-w-0 flex-col gap-1">
                    <CardTitle className="truncate">{room.name}</CardTitle>
                    <p className="font-mono text-xs text-muted-foreground">
                      {room.code} · {room.subnet} · desde {room.createdAt}
                    </p>
                  </div>
                  <div className="flex shrink-0 items-center gap-2">
                    <Badge variant="secondary" className="tabular-nums">
                      {here}/{room.members.length} conectados · máx. {room.maxMembers}
                    </Badge>
                    <Button
                      variant="ghost"
                      size="icon"
                      disabled={pending}
                      aria-label={`Apagar ${room.name}`}
                      onClick={() => setDeleting(room)}
                    >
                      <Trash2 />
                    </Button>
                  </div>
                </CardHeader>
                <CardContent>
                  <ul className="flex flex-col divide-y">
                    {room.members.map((member) => (
                      <li
                        key={member.accountId}
                        className="flex items-center justify-between gap-2 py-2 text-sm"
                      >
                        <span className="flex min-w-0 items-center gap-2">
                          <StatusDot tone={STATUS_TONE[member.status]} />
                          <span className="truncate">{member.nickname}</span>
                          {member.owner ? <Badge variant="outline">dono</Badge> : null}
                        </span>
                        <span className="flex shrink-0 items-center gap-3 text-xs text-muted-foreground">
                          <span>{MEMBER_STATUS_LABEL[member.status]}</span>
                          <span className="font-mono">{member.address}</span>
                        </span>
                      </li>
                    ))}
                  </ul>
                </CardContent>
              </Card>
            )
          })}
        </div>
      )}

      <AlertDialog open={deleting !== null} onOpenChange={(open) => !open && setDeleting(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Apagar {deleting?.name}?</AlertDialogTitle>
            <AlertDialogDescription>
              Todo mundo sai da sala e a rede dela some dos apps em até um minuto. Não dá para
              desfazer: para voltar, alguém cria outra sala.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancelar</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() => {
                const room = deleting
                if (room)
                  startTransition(async () => toastResult(await deleteRoom(room.id, room.name)))
              }}
            >
              Apagar sala
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
