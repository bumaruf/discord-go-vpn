import { ChevronLeft } from 'lucide-react'
import Link from 'next/link'
import { Avatar } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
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
import type { Room } from '@/lib/rooms'
import { accountHref, ROUTES } from '../routes'
import { MEMBER_STATUS_LABEL, MEMBER_STATUS_TONE, memberStatus } from './member-status'
import { RoomHeading } from './room-heading'
import { formatShortDay } from '@/lib/dates'
import { showCode } from './room-view'

export function RoomDetail({ room, adminId }: { room: Room; adminId: string }) {
  return (
    <div className="flex flex-col gap-6">
      <Link
        href={ROUTES.rooms.href}
        className="-my-2 flex h-11 items-center gap-1 self-start rounded-lg pr-2 text-[13px] text-muted-foreground hover:text-foreground md:hidden"
      >
        <ChevronLeft className="size-4" aria-hidden />
        Todas as salas
      </Link>

      <RoomHeading
        id={room.id}
        name={room.name}
        description={`${room.members.length} de ${room.max_members} pessoas · criada em ${formatShortDay(room.created_at)}`}
      />

      <Card className="px-4">
        <dl className="grid grid-cols-2 gap-4">
          <Fact term="Código">{showCode(room.code)}</Fact>
          <Fact term="Rede">{room.subnet}</Fact>
        </dl>
      </Card>

      <Section title="Membros">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-1/2 max-sm:w-[68%]">Membro</TableHead>
              <TableHead className="w-[28%] max-sm:hidden">Endereço</TableHead>
              <TableHead className="w-[22%] max-sm:w-[32%]">Agora</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {room.members.map((member) => (
              <MemberRow
                key={member.account_id}
                member={member}
                self={member.account_id === adminId}
              />
            ))}
          </TableBody>
        </Table>
      </Section>
    </div>
  )
}

function Fact({ term, children }: { term: string; children: string }) {
  return (
    <div className="min-w-0">
      <dt className="mb-0.5 text-xs text-muted-foreground">{term}</dt>
      <dd className="font-mono text-[13px] wrap-anywhere">{children}</dd>
    </div>
  )
}

function MemberRow({ member, self }: { member: Room['members'][number]; self: boolean }) {
  const status = memberStatus(member)

  return (
    <TableRow>
      <TableCell className="max-sm:py-1">
        <span className="flex min-w-0 items-center gap-3">
          <Avatar name={member.nickname} self={self} />
          <span className="flex min-w-0 flex-col">
            <Link
              href={accountHref(member.account_id)}
              className="truncate text-sm font-medium underline-offset-4 hover:underline max-sm:py-3"
            >
              {member.nickname}
            </Link>
            <span className="-mt-3 pb-1.5 font-mono text-xs text-muted-foreground sm:hidden">
              {member.address}
            </span>
          </span>
          {member.owner ? <Badge variant="outline">dono</Badge> : null}
        </span>
      </TableCell>
      <TableCell className="font-mono max-sm:hidden">{member.address}</TableCell>
      <TableCell>
        <span className="flex items-center gap-2">
          <StatusDot tone={MEMBER_STATUS_TONE[status]} />
          {MEMBER_STATUS_LABEL[status]}
        </span>
      </TableCell>
    </TableRow>
  )
}
