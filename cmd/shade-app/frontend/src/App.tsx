import { useEffect, useState } from 'react'
import { api, on, type Link } from './api'
import { Shell, type Section } from './components/Shell'
import { Home } from './screens/Home'
import { Login } from './screens/Login'
import { NewRoom } from './screens/NewRoom'
import { RoomView } from './screens/RoomView'
import { Rooms } from './screens/Rooms'
import { Settings } from './screens/Settings'
import { Transfers } from './screens/Transfers'
import { restoredScreen } from './screen'
import { useAppState, useRooms } from './store'

export type Screen =
  | { name: 'home' }
  | { name: 'rooms' }
  | { name: 'room'; id: string }
  | { name: 'new'; mode: 'create' | 'join'; link?: Link }
  | { name: 'transfers' }
  | { name: 'settings' }

export function App() {
  const state = useAppState()
  const loggedIn = state?.logged_in ?? false
  const { rooms, error, reload } = useRooms(loggedIn)
  const [screen, setScreen] = useState<Screen>({ name: 'home' })
  const [invite, setInvite] = useState<Link | null>(null)
  // The server of a room link opened before signing in, where its account is.
  const [roomServer, setRoomServer] = useState('')

  useEffect(() => {
    api.reopenedScreen().then((saved) => saved && setScreen(restoredScreen(saved)))
  }, [])

  useEffect(() => {
    api.setScreen(JSON.stringify(screen))
  }, [screen])

  useEffect(() => {
    const open = (link: Link) => {
      api.takeLink()
      if (link.kind === 'signup') setInvite(link)
      else {
        setScreen({ name: 'new', mode: 'join', link })
        setRoomServer(link.server ?? '')
      }
    }
    api.takeLink().then((link) => link && open(link))
    return on<Link>('link', open)
  }, [])

  // A room link opened before signing in is still there after.
  useEffect(() => {
    if (loggedIn) {
      setInvite(null)
      setRoomServer('')
    }
    else setScreen((s) => (s.name === 'new' ? s : { name: 'home' }))
  }, [loggedIn])

  if (!state) return null

  if (!loggedIn)
    return <Login state={state} invite={invite} roomServer={roomServer} onDropInvite={() => setInvite(null)} />

  const section: Section =
    screen.name === 'settings' || screen.name === 'home' || screen.name === 'transfers' ? screen.name : 'rooms'

  return (
    <Shell state={state} rooms={rooms} section={section} go={setScreen}>
      {screen.name === 'home' && <Home state={state} rooms={rooms} go={setScreen} />}
      {screen.name === 'rooms' && <Rooms state={state} rooms={rooms} error={error} go={setScreen} />}
      {screen.name === 'room' && (
        <RoomView
          key={screen.id}
          state={state}
          room={rooms?.find((r) => r.id === screen.id) ?? null}
          loaded={rooms !== null}
          reload={reload}
          go={setScreen}
        />
      )}
      {screen.name === 'new' && <NewRoom key={screen.mode + (screen.link?.code ?? '')} initial={screen} state={state} go={setScreen} />}
      {screen.name === 'transfers' && <Transfers state={state} />}
      {screen.name === 'settings' && <Settings state={state} />}
    </Shell>
  )
}
