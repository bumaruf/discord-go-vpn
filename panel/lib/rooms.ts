import 'server-only'

import { actOnProvisiond, readProvisiond } from './provisiond'

/** GET /admin/rooms, the same shape as the app's GET /v2/rooms (testdata/contracts/rooms.json). */
export interface RoomsResponse {
  rooms: {
    id: string
    name: string
    code: string
    owner_id: string
    max_members: number
    subnet: string
    created_at: string
    members: {
      account_id: string
      nickname: string
      address: string
      owner: boolean
      online: boolean
      switched_off: boolean
      name_taken: boolean
    }[]
  }[]
}

/** How many rooms fit in the server's network: MaxRooms in internal/provisiond/rooms. */
export const MAX_ROOMS = 254

export type Room = RoomsResponse['rooms'][number]

/** Every room, by network. */
export async function listRooms(): Promise<Room[]> {
  const { rooms } = await readProvisiond<RoomsResponse>('/admin/rooms')
  return rooms
}

export function deleteRoom(roomId: string) {
  return actOnProvisiond('DELETE', `/admin/rooms/${encodeURIComponent(roomId)}`)
}
