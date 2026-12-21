import { useEffect, useState } from 'react'
import { api, on, type Link } from './api'
import { Shell } from './components/Shell'
import { Home } from './screens/Home'
import { Login } from './screens/Login'
import { Rooms } from './screens/Rooms'
import { Settings } from './screens/Settings'
import { Transfers } from './screens/Transfers'
import { restoredScreen, sectionOf } from './screen'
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
  // The room last on screen, which the rooms go back to from the other tabs.
  const [lastRoom, setLastRoom] = useState('')
  const [invite, setInvite] = useState<Link | null>(null)
  // The server of a room link opened before signing in, where its account is.
  const [roomServer, setRoomServer] = useState('')

  useEffect(() => {
    api.reopenedScreen().then((saved) => saved && setScreen(restoredScreen(saved)))
  }, [])

  useEffect(() => {
    api.setScreen(JSON.stringify(screen))
    if (screen.name === 'room') setLastRoom(screen.id)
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

  const section = sectionOf(screen)

  return (
    <Shell state={state} rooms={rooms} section={section} go={setScreen}>
      {screen.name === 'home' && <Home state={state} rooms={rooms} go={setScreen} />}
      {section === 'rooms' && (
        <Rooms
          state={state}
          rooms={rooms}
          error={error}
          reload={reload}
          screen={screen}
          chosen={screen.name === 'room' ? screen.id : lastRoom}
          go={setScreen}
        />
      )}
      {screen.name === 'transfers' && <Transfers state={state} />}
      {screen.name === 'settings' && <Settings state={state} />}
    </Shell>
  )
}
