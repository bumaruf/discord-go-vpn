import { KeyRound, Plus } from 'lucide-react'
import type { Room, State } from '../api'
import type { Screen } from '../App'
import { NetworkBanner } from '../components/NetworkBanner'
import { RoomCard } from '../components/RoomCard'
import { Button, Card, ErrorText } from '../components/ui'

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
    <div className="flex flex-col gap-5">
      <div className="flex items-end justify-between">
        <div className="flex flex-col gap-1">
          <h1 className="text-[28px] font-semibold leading-[34px] tracking-tight">Salas</h1>
          <span className="text-muted-foreground">Uma rede local com a galera, para jogar como se estivessem na mesma casa.</span>
        </div>
        <div className={unavailable ? 'hidden' : 'flex gap-2'}>
          <Button variant="outline" onClick={() => go({ name: 'new', mode: 'join' })}>
            <KeyRound />
            Entrar com código
          </Button>
          <Button onClick={() => go({ name: 'new', mode: 'create' })}>
            <Plus />
            Criar sala
          </Button>
        </div>
      </div>
      <NetworkBanner state={state} />
      {!unavailable && <ErrorText>{error}</ErrorText>}
      {!unavailable && rooms?.length === 0 && (
        <Card className="p-6 text-muted-foreground">Você ainda não está em nenhuma sala.</Card>
      )}
      <div className="grid grid-cols-2 gap-3">
        {rooms?.map((room) => (
          <RoomCard key={room.id} room={room} state={state} open={() => go({ name: 'room', id: room.id })} />
        ))}
      </div>
    </div>
  )
}
