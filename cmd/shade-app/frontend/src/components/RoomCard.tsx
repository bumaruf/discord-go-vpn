import type { Room, State } from '../api'
import { showCode } from '../format'
import { roomBadge, roomReach } from '../rooms'
import { Avatar, Badge, Card, cn } from './ui'

const shownAvatars = 6

/** A room in the list: its code and subnet, who is online and whether this PC reaches them directly. */
export function RoomCard({ room, state, open }: { room: Room; state: State; open: () => void }) {
  const reach = roomReach(room, state.account.id, state.network.direct ?? [])

  return (
    <Card className="transition-colors hover:border-input">
      <button type="button" onClick={open} className="flex w-full flex-col gap-3 p-4 text-left">
        <div className="flex w-full items-start justify-between gap-2">
          <div className="flex min-w-0 flex-col gap-1">
            <span className="truncate text-base leading-5 font-medium">{room.name}</span>
            <span className="font-mono text-xs text-muted-foreground">
              {showCode(room.code)} · {room.subnet}
            </span>
          </div>
          <Badge>{roomBadge(room)}</Badge>
        </div>
        <div className="flex items-center gap-3">
          <div className="flex -space-x-1.5">
            {room.members.slice(0, shownAvatars).map((m) => (
              <Avatar key={m.account_id} name={m.nickname} dim={!m.online} />
            ))}
          </div>
          {reach && (
            <span className={cn('text-xs', reach.direct ? 'text-success' : 'text-muted-foreground')}>{reach.text}</span>
          )}
        </div>
      </button>
    </Card>
  )
}
