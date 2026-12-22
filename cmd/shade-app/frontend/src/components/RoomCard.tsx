import { useEffect, useRef } from 'react'
import type { Room, State } from '../api'
import { roomSummary, roomSwitch } from '../rooms'
import { cn } from './cn'

/** A room in the list beside the one on screen: its name and who else is online in it. */
export function RoomCard({ room, state, current, onPick }: { room: Room; state: State; current: boolean; onPick: () => void }) {
  const { text, online } = roomSummary(room, state.account.id)
  const off = roomSwitch(room, state) === 'off'
  const button = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (current) button.current?.scrollIntoView({ block: 'nearest' })
  }, [current])

  return (
    <button
      ref={button}
      type="button"
      aria-current={current ? 'true' : undefined}
      title={room.name}
      onClick={onPick}
      className={cn(
        'flex h-[52px] w-full flex-col justify-center rounded-[10px] border px-2.5 text-left press',
        current ? 'border-line-medallion bg-popover shadow-raised' : 'border-transparent hover:bg-surface-hover',
      )}
    >
      <span className="w-full truncate leading-[18px] font-medium">{room.name}</span>
      <span className="flex w-full items-center gap-1.5 text-xs leading-4 text-faint">
        <span aria-hidden className={cn('size-1.5 flex-none rounded-full', off ? 'bg-idle' : online ? 'bg-success' : 'bg-disabled')} />
        <span className="truncate">
          {off && 'desligada · '}
          {text}
        </span>
      </span>
    </button>
  )
}
