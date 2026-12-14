import { KeyRound, Plus } from 'lucide-react'
import { useEffect, useState } from 'react'
import { api, on, type Room, type RoomEvent, type State } from '../api'
import type { Screen } from '../App'
import { DiscordCard } from '../components/DiscordCard'
import { NetworkBanner } from '../components/NetworkBanner'
import { RoomCard } from '../components/RoomCard'
import { Avatar, Button, Card } from '../components/ui'
import { age, eventVerb, greeting } from '../format'

export function Home({ state, rooms, go }: { state: State; rooms: Room[] | null; go: (s: Screen) => void }) {
  const events = useActivity()
  const unavailable = state.network.state === 'unavailable'
  const live = (rooms ?? []).filter((r) => r.members.some((m) => m.online && m.account_id !== state.account.id)).length

  return (
    <div className="flex flex-col gap-[22px]">
      <div className="flex items-end justify-between">
        <div className="flex flex-col gap-1">
          <h1 className="text-[28px] font-semibold leading-[34px] tracking-tight">
            {greeting()}, {state.account.nickname}
          </h1>
          <span className="text-muted-foreground">
            {rooms === null || unavailable
              ? ' '
              : live === 0
                ? 'Ninguém online nas suas salas agora'
                : live === 1
                  ? '1 sala com gente online agora'
                  : `${live} salas com gente online agora`}
          </span>
        </div>
        <div className={unavailable ? 'hidden' : 'flex gap-2'}>
          <Button onClick={() => go({ name: 'new', mode: 'join' })}>
            <KeyRound />
            Entrar com código
          </Button>
          <Button variant="primary" onClick={() => go({ name: 'new', mode: 'create' })}>
            <Plus />
            Criar sala
          </Button>
        </div>
      </div>

      <DiscordCard state={state} />

      {unavailable ? (
        <NetworkBanner state={state} />
      ) : (
        <div className="grid grid-cols-[1fr_340px] gap-5">
          <div className="flex flex-col gap-3">
            {rooms?.length === 0 && (
              <Card className="flex flex-col items-start gap-3 p-6">
                <span className="text-base font-semibold">Nenhuma sala ainda</span>
                <span className="text-muted-foreground">
                  Crie uma e mande o código para a galera, ou entre com o código que te mandaram.
                </span>
              </Card>
            )}
            {rooms?.map((room) => (
              <RoomCard key={room.id} room={room} state={state} open={() => go({ name: 'room', id: room.id })} />
            ))}
          </div>
          <Card className="flex flex-col self-start p-5">
            <span className="mb-3 font-medium">Atividade nas suas salas</span>
            {events.length === 0 && <span className="text-[13px] text-muted-foreground">Nada por aqui ainda.</span>}
            <ul className="flex flex-col gap-3">
              {events.slice(0, 8).map((e) => (
                <li key={e.id} className="flex items-start gap-2.5 text-[13px]">
                  <Avatar name={e.actor_nickname} className="size-6 text-[10px]" />
                  <span className="flex-1 text-muted-foreground">
                    <b className="font-medium text-foreground">{e.actor_nickname}</b>{' '}
                    {eventVerb(e.kind, e.target_nickname, e.detail)} em{' '}
                    <span className="text-foreground">{e.room_name}</span>
                  </span>
                  <span className="text-xs text-muted-foreground">{age(e.at)}</span>
                </li>
              ))}
            </ul>
          </Card>
        </div>
      )}
    </div>
  )
}

function useActivity(): RoomEvent[] {
  const [events, setEvents] = useState<RoomEvent[]>([])
  useEffect(() => {
    const load = () =>
      api
        .activity()
        .then(setEvents)
        .catch(() => {})
    load()
    return on('rooms', load)
  }, [])
  return events
}
