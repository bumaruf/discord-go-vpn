import { useEffect, useState } from 'react'
import { api } from '../api'

/** The room name a nickname gives, empty when it gives none; null for no nickname, or before Go first answers. */
export function useRoomName(nickname: string, known: string | null = null): string | null {
  const [roomName, setRoomName] = useState(known)
  useEffect(() => {
    let current = true
    api.roomName(nickname).then((name) => current && setRoomName(nickname.trim() ? name : null))
    return () => {
      current = false
    }
  }, [nickname])
  return roomName
}
