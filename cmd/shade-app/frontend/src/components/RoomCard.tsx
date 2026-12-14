import { ChevronRight } from 'lucide-react'
import type { Room, State } from '../api'
import { Avatar, Card, cn } from './ui'

/** A room in the lists: who is online and whether this PC reaches them directly. */
export function RoomCard({ room, state, open }: { room: Room; state: State; open: () => void }) {
  const online = room.members.filter((m) => m.online)
  const others = online.filter((m) => m.account_id !== state.account.id)
  const direct = new Set(state.network.direct ?? [])
  const allDirect = others.length > 0 && others.every((m) => direct.has(m.account_id))
  const here = online.some((m) => m.account_id === state.account.id)

  return (
    <Card className="group transition-colors hover:border-input">
      <button type="button" onClick={open} className="flex w-full items-center gap-4 p-5 text-left">
        <div className="flex min-w-0 flex-1 flex-col gap-2">
          <div className="flex items-baseline gap-2">
            <span className="truncate text-base font-semibold">{room.name}</span>
            <span className="text-[13px] text-muted-foreground">
              {online.length === 0 ? 'ninguém online' : `${online.length} de ${room.max_members} online`}
            </span>
          </div>
          <div className="flex items-center gap-3">
            <div className="flex -space-x-1.5">
              {room.members.slice(0, 6).map((m) => (
                <Avatar key={m.account_id} name={m.nickname} dim={!m.online} />
              ))}
            </div>
            <span className={cn('text-xs', allDirect ? 'text-success' : 'text-muted-foreground')}>
              {here && others.length > 0
                ? allDirect
                  ? 'conexão direta com todos'
                  : 'você está aqui'
                : here
                  ? 'você está aqui'
                  : ''}
            </span>
          </div>
        </div>
        <ChevronRight className="size-4 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
      </button>
    </Card>
  )
}
