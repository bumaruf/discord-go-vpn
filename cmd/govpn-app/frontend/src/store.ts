import { useCallback, useEffect, useState } from 'react'
import { api, on, type Room, type State } from './api'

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

/** The account's rooms, reloaded whenever the server says they changed. */
export function useRooms(enabled: boolean): { rooms: Room[] | null; error: string; reload: () => void } {
  const [rooms, setRooms] = useState<Room[] | null>(null)
  const [error, setError] = useState('')
  const reload = useCallback(() => {
    api
      .rooms()
      .then((list) => {
        setRooms(list)
        setError('')
      })
      .catch((err: unknown) => setError(err instanceof Error ? err.message : String(err)))
  }, [])
  useEffect(() => {
    if (!enabled) return
    reload()
    return on('rooms', reload)
  }, [enabled, reload])
  return { rooms, error, reload }
}
