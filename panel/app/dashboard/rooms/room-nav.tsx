'use client'

import Link from 'next/link'
import { useEffect, useRef } from 'react'
import { StatusDot } from '@/components/ui/status-dot'
import { roomHref } from '../routes'
import type { Presence } from './room-view'

export function RoomNav({
  rooms,
  currentId,
}: {
  rooms: { id: string; name: string; presence: Presence }[]
  currentId: string
}) {
  const nav = useRef<HTMLElement>(null)
  const count = useRef(rooms.length)

  // Deleting a room takes away the button that had the focus.
  useEffect(() => {
    const deleted = rooms.length < count.current
    count.current = rooms.length
    if (deleted && document.activeElement === document.body) nav.current?.focus()
  }, [rooms.length])

  return (
    <nav
      ref={nav}
      tabIndex={-1}
      aria-label="Salas"
      className="flex flex-col gap-1 rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {rooms.map((room) => (
        <Link
          key={room.id}
          href={roomHref(room.id)}
          aria-current={room.id === currentId ? 'true' : undefined}
          className="flex flex-col rounded-xl border border-transparent px-3 py-2.5 outline-none hover:bg-card focus-visible:ring-2 focus-visible:ring-ring max-md:border-border max-md:bg-card md:aria-[current=true]:border-input md:aria-[current=true]:bg-[#141414]"
        >
          <span className="truncate text-sm font-medium">{room.name}</span>
          <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <StatusDot tone={room.presence.online > 0 ? 'online' : 'offline'} />
            {room.presence.text}
          </span>
        </Link>
      ))}
    </nav>
  )
}
