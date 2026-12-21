import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errorText, on, type Room, type State, type Transfer } from './api'

/** The frame's state, kept in step with the Go side's "state" events. */
export function useAppState(): State | null {
  const [state, setState] = useState<State | null>(null)
  useEffect(() => {
    let alive = true
    api.state().then((s) => alive && setState(s))
    const off = on<State>('state', setState)
    return () => {
      alive = false
      off()
    }
  }, [])
  return state
}

export type RoomList = {
  rooms: Room[] | null
  error: string
  reload: () => void
  /** Shows a room just created or joined, or stops showing one just left, before the server's list says so. */
  add: (room: Room) => void
  remove: (id: string) => void
}

/** The account's rooms, reloaded whenever the server says they changed. */
export function useRooms(enabled: boolean): RoomList {
  const [rooms, setRooms] = useState<Room[] | null>(null)
  const [error, setError] = useState('')
  // Only the latest ask may answer: an older list would bring back a room that is gone.
  const latest = useRef(0)
  const reload = useCallback(() => {
    const ask = ++latest.current
    api
      .rooms()
      .then((list) => {
        if (ask !== latest.current) return
        setRooms(list)
        setError('')
      })
      .catch((err: unknown) => ask === latest.current && setError(errorText(err)))
  }, [])
  const change = useCallback(
    (next: (list: Room[]) => Room[]) => {
      setRooms((list) => next(list ?? []))
      reload()
    },
    [reload],
  )
  const add = useCallback((room: Room) => change((list) => [...list.filter((r) => r.id !== room.id), room]), [change])
  const remove = useCallback((id: string) => change((list) => list.filter((r) => r.id !== id)), [change])

  useEffect(() => {
    if (!enabled) return
    reload()
    const off = on('rooms', reload)
    return () => {
      off()
      // The next account starts without this one's rooms, or their answer still on its way.
      latest.current++
      setRooms(null)
      setError('')
    }
  }, [enabled, reload])
  return { rooms, error, reload, add, remove }
}

/** This run's file transfers, kept in step with the Go side's "transfers" events. */
export function useTransfers(): Transfer[] {
  const [transfers, setTransfers] = useState<Transfer[]>([])
  useEffect(() => {
    let alive = true
    api.transfers().then((list) => alive && setTransfers(list))
    const off = on<Transfer[] | null>('transfers', (list) => setTransfers(list ?? []))
    return () => {
      alive = false
      off()
    }
  }, [])
  return transfers
}
