import { DoorOpen } from 'lucide-react'
import { Card } from '@/components/ui/card'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { ReadFailed } from '@/components/read-failed'
import { PageHeader } from '@/components/ui/page-header'
import { requireAdminPage } from '@/lib/require-admin'
import { listRooms, type Room } from '@/lib/rooms'
import { MAX_ROOMS } from '@/lib/settings-limits'
import { cn } from '@/lib/utils'
import { ROOM_PARAM, ROUTES } from '../routes'
import { RoomDetail } from './room-detail'
import { RoomNav } from './room-nav'
import { findRoom, presence, sortRooms } from './room-view'

export const dynamic = 'force-dynamic'

export default async function RoomsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>
}) {
  const admin = await requireAdminPage()
  const rooms = await loadRooms()

  if (!rooms) {
    return (
      <>
        <PageHeader title={ROUTES.rooms.title} />
        <ReadFailed title="Não consegui ler as salas">
          O banco não respondeu, ou o servidor está sem a interface das salas (wg1). As salas que já
          estão conectadas continuam funcionando.
        </ReadFailed>
      </>
    )
  }

  const { room, chosen } = findRoom(rooms, (await searchParams)[ROOM_PARAM])

  return (
    <>
      <PageHeader
        title={ROUTES.rooms.title}
        description={`${rooms.length} ${rooms.length === 1 ? 'sala' : 'salas'} de ${MAX_ROOMS} · quem cria e cuida é quem usa, no app`}
      />
      {room ? (
        // A phone shows one side at a time: the list, or the room chosen in it.
        <div className="grid items-start gap-6 md:grid-cols-[264px_minmax(0,1fr)]">
          <div className={cn('min-w-0', chosen && 'max-md:hidden')}>
            <RoomNav
              currentId={room.id}
              rooms={rooms.map(({ id, name, members }) => ({
                id,
                name,
                presence: presence(members),
              }))}
            />
          </div>
          <div className={cn('min-w-0', !chosen && 'max-md:hidden')}>
            <RoomDetail key={room.id} room={room} adminId={admin.id} />
          </div>
        </div>
      ) : (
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
      )}
    </>
  )
}

async function loadRooms(): Promise<Room[] | null> {
  try {
    return sortRooms(await listRooms())
  } catch (error) {
    console.error('failed to list rooms', error)
    return null
  }
}
