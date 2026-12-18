import type { Room, State } from '../api'
import type { Screen } from '../App'
import { NetworkBanner } from '../components/NetworkBanner'
import { PageHeader } from '../components/PageHeader'
import { RoomActions } from '../components/RoomActions'
import { RoomCard } from '../components/RoomCard'
import { Card, ErrorText } from '../components/ui'

export function Rooms({
  state,
  rooms,
  error,
  go,
}: {
  state: State
  rooms: Room[] | null
  error: string
  go: (s: Screen) => void
}) {
  const unavailable = state.network.state === 'unavailable'
  return (
    <>
      <PageHeader
        title="Salas"
        description="Uma rede local com a galera, como se estivessem na mesma casa."
        actions={!unavailable && <RoomActions go={go} />}
      />
      <NetworkBanner state={state} />
      {!unavailable && <ErrorText>{error}</ErrorText>}
      {!unavailable && rooms?.length === 0 && (
        <Card className="p-6 text-muted-foreground">Você ainda não está em nenhuma sala.</Card>
      )}
      {rooms && rooms.length > 0 && (
        <div className="grid grid-cols-2 gap-3">
          {rooms.map((room) => (
            <RoomCard key={room.id} room={room} state={state} open={() => go({ name: 'room', id: room.id })} />
          ))}
        </div>
      )}
    </>
  )
}
