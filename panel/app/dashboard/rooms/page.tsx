import { CircleAlert } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { PageHeader } from '@/components/ui/page-header'
import { requireAdminPage } from '@/lib/require-admin'
import { listRooms } from '@/lib/rooms'
import { ROUTES } from '../routes'
import { memberStatus } from './member-status'
import { RoomList, type RoomCard } from './room-list'

export const dynamic = 'force-dynamic'

const shortDate = new Intl.DateTimeFormat('pt-BR', { dateStyle: 'short' })

export default async function RoomsPage() {
  await requireAdminPage()
  const rooms = await loadRooms()

  if (!rooms) {
    return (
      <>
        <PageHeader title={ROUTES.rooms.title} />
        <Alert variant="destructive">
          <CircleAlert />
          <AlertTitle>Não consegui ler as salas</AlertTitle>
          <AlertDescription>
            O banco não respondeu, ou o servidor está sem a interface das salas (wg1). As salas que
            já estão conectadas continuam funcionando.
          </AlertDescription>
        </Alert>
      </>
    )
  }

  return <RoomList rooms={rooms} />
}

async function loadRooms(): Promise<RoomCard[] | null> {
  try {
    const rooms = await listRooms()
    return rooms.map((room) => ({
      id: room.id,
      name: room.name,
      code: room.code,
      subnet: room.subnet,
      maxMembers: room.max_members,
      createdAt: shortDate.format(new Date(room.created_at)),
      members: room.members.map((m) => ({
        accountId: m.account_id,
        nickname: m.nickname,
        address: m.address,
        owner: m.owner,
        status: memberStatus(m),
      })),
    }))
  } catch (error) {
    console.error('failed to list rooms', error)
    return null
  }
}
