import { api, errorText, type Room, type State } from '../api'
import { roomSwitch, serviceDown, type RoomSwitchState } from '../rooms'
import { Switch } from './Switch'

/** The color of the switch's state in words. */
export const switchTextColor: Record<RoomSwitchState, string> = {
  off: 'text-muted-foreground',
  connecting: 'text-warning',
  on: 'text-success',
}

/** Turns this PC's connection to a room on and off. onError hears why a click failed, and '' at each click. */
export function RoomSwitch({
  room,
  state,
  describedBy,
  onError,
}: {
  room: Room
  state: State
  describedBy: string
  onError: (text: string) => void
}) {
  async function change(on: boolean) {
    onError('')
    try {
      await api.switchRoom(room.id, on)
    } catch (err) {
      onError(errorText(err))
    }
  }

  return (
    <Switch
      label={`Conexão com a sala ${room.name}`}
      describedBy={describedBy}
      state={roomSwitch(room, state)}
      disabled={serviceDown(state)}
      onChange={change}
    />
  )
}
