import { api, errorText, type Room, type State } from '../api'
import { roomSwitch } from '../rooms'
import { Switch } from './Switch'

/** Turns this PC's connection to a room on and off. onError hears why a click failed, and '' at each click. */
export function RoomSwitch({ room, state, onError }: { room: Room; state: State; onError: (text: string) => void }) {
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
      state={roomSwitch(room, state)}
      disabled={state.network.state === 'no_service'}
      onChange={change}
    />
  )
}
