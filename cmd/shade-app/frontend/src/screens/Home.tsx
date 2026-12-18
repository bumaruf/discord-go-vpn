import { ChevronRight } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { api, on, type Room, type RoomEvent, type State } from '../api'
import type { Screen } from '../App'
import { DiscordCard } from '../components/DiscordCard'
import { NetworkBanner } from '../components/NetworkBanner'
import { PageHeader } from '../components/PageHeader'
import { RoomActions } from '../components/RoomActions'
import { Avatar, Card, CardHeader } from '../components/ui'
import { age, eventVerb } from '../format'
import { onlineSummary } from '../home'
import { roomPresence } from '../rooms'
import { homeRooms, onlineRoomCount, recentActivity } from '../summary'

export function Home({ state, rooms, go }: { state: State; rooms: Room[] | null; go: (s: Screen) => void }) {
  const events = useActivity()
  const me = state.account.id
  const unavailable = state.network.state === 'unavailable'

  return (
    <>
      <PageHeader
        title="Início"
        // A non-breaking space keeps the line's height while there is nothing to say.
        description={rooms === null || unavailable ? ' ' : onlineSummary(onlineRoomCount(rooms, me))}
        actions={!unavailable && <RoomActions go={go} />}
      />

      <DiscordCard state={state} />

      {unavailable ? (
        <NetworkBanner state={state} />
      ) : (
        <div className="grid flex-1 grid-cols-[minmax(0,1fr)_248px] gap-4">
          <Section label="Suas salas">
            <CardHeader
              title="Suas salas"
              action={
                <button
                  type="button"
                  onClick={() => go({ name: 'rooms' })}
                  className="text-[13px] text-muted-foreground hover:text-foreground"
                >
                  Ver todas
                </button>
              }
            />
            {rooms?.length === 0 && (
              <div className="flex flex-col gap-1 p-4">
                <span className="font-medium">Nenhuma sala ainda</span>
                <span className="text-[13px] text-muted-foreground">
                  Crie uma e mande o código para a galera, ou entre com o código que te mandaram.
                </span>
              </div>
            )}
            {homeRooms(rooms, me).map((room) => (
              <RoomRow key={room.id} room={room} open={() => go({ name: 'room', id: room.id })} />
            ))}
          </Section>

          <Section label="Atividade">
            <CardHeader title="Atividade" />
            {events.length === 0 && <p className="px-4 py-3 text-[13px] text-muted-foreground">Nada por aqui ainda.</p>}
            <ul className="flex flex-col py-1">
              {recentActivity(events).map((e) => (
                <li key={e.id} className="flex items-start gap-2.5 px-4 py-[5px]">
                  <Avatar name={e.actor_nickname} className="mt-px" />
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="truncate text-[13px] leading-[18px] text-muted-foreground">
                      <b className="font-medium text-foreground">{e.actor_nickname}</b>{' '}
                      {eventVerb(e.kind, e.target_nickname, e.detail)}
                    </span>
                    <span className="truncate text-xs leading-4 text-muted-foreground">
                      {e.room_name} · {age(e.at)}
                    </span>
                  </span>
                </li>
              ))}
            </ul>
          </Section>
        </div>
      )}
    </>
  )
}

function Section({ label, children }: { label: string; children: ReactNode }) {
  return (
    <section aria-label={label} className="min-w-0">
      <Card className="flex h-full flex-col overflow-hidden">{children}</Card>
    </section>
  )
}

function RoomRow({ room, open }: { room: Room; open: () => void }) {
  return (
    <button
      type="button"
      onClick={open}
      className="flex h-11 flex-none items-center gap-3 border-b border-muted px-4 text-left transition-colors hover:bg-muted/50"
    >
      <span className="flex min-w-0 flex-1 items-baseline gap-2 overflow-hidden whitespace-nowrap">
        <span className="truncate font-medium">{room.name}</span>
        <span className="text-[13px] text-muted-foreground">{roomPresence(room)}</span>
      </span>
      <span className="flex pl-1.5">
        {room.members.slice(0, 6).map((m) => (
          <Avatar key={m.account_id} name={m.nickname} dim={!m.online} className="-ml-1.5" />
        ))}
      </span>
      <ChevronRight className="size-4 text-muted-foreground" />
    </button>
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
