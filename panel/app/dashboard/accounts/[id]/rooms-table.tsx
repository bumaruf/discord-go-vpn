import Link from 'next/link'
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
import type { AccountRoom } from '@/lib/account-view'
import { MEMBER_STATUS_LABEL, MEMBER_STATUS_TONE, memberStatus } from '../../rooms/member-status'
import { roomHref } from '../../routes'

export function RoomsTable({ rooms, known }: { rooms: AccountRoom[]; known: boolean }) {
  if (rooms.length === 0) {
    return (
      <Card className="px-4 text-[13px] text-muted-foreground">
        {known
          ? 'Não participa de nenhuma sala.'
          : 'O servidor não respondeu sobre as salas, ou está sem a interface delas (wg1).'}
      </Card>
    )
  }

  return (
    <Table>
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <TableHead className="sm:w-[44%]">Sala</TableHead>
          <TableHead className="w-[30%] max-sm:hidden">Endereço</TableHead>
          <TableHead className="w-28 sm:w-[26%]">Agora</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rooms.map(({ room, member }) => {
          const status = memberStatus(member)
          return (
            <TableRow key={room.id}>
              <TableCell>
                <Link
                  href={roomHref(room.id)}
                  className="block truncate rounded-sm font-medium outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
                >
                  {room.name}
                </Link>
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
        })}
      </TableBody>
    </Table>
  )
}
