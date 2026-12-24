import { useEffect, useState, type ReactNode } from 'react'
import { api, on, type Link, type Room } from './api'
import { Centered } from './components/Centered'
import { ErrorReportsNotice } from './components/ErrorReportsNotice'
import { useWindowFocus } from './components/focus'
import { Shell } from './components/Shell'
import { Spinner } from './components/Spinner'
import { useSettled } from './components/useSettled'
import { FramelessProvider, WindowBar } from './components/WindowFrame'
import { Files } from './screens/Files'
import { FirstNickname } from './screens/FirstNickname'
import { Home } from './screens/Home'
import { Login } from './screens/Login'
import { Rooms } from './screens/Rooms'
import { Settings } from './screens/Settings'
import { watchEditing } from './editing'
import { restoredScreen, sectionOf } from './screen'
import { useAppState, useRooms } from './store'
import { useShareLink } from './useShareLink'

export type Screen =
  | { name: 'home' }
  | { name: 'rooms' }
  | { name: 'room'; id: string }
  | { name: 'new'; mode: 'create' | 'join'; link?: Link }
  | { name: 'transfers' }
  | { name: 'settings' }

export function App() {
  return (
    <FramelessProvider>
      <Screens />
      <ErrorReportsNotice />
    </FramelessProvider>
  )
}

function Screens() {
  useWindowFocus()
  const state = useAppState()
  const loggedIn = state?.logged_in ?? false
  const roomList = useRooms(loggedIn)
  const { rooms } = roomList
  // It lives with the app, so leaving the screen loses nothing of it.
  const shareLink = useShareLink()
  const settled = useSettled(state)
  const [screen, setScreen] = useState<Screen>({ name: 'home' })
  // Outlives the rooms screen, which comes back from another tab on the same room.
  const [lastRoom, setLastRoom] = useState<Room | null>(null)
  // Until the app opens again, or another account signs in.
  const [nicknameSkipped, setNicknameSkipped] = useState(false)

  useEffect(() => {
    api.reopenedScreen().then((saved) => saved && setScreen(restoredScreen(saved)))
  }, [])

  useEffect(() => watchEditing(api.setEditing), [])

  // A reopened window comes back on the room too, which the rooms screen names only once picked.
  const shown = screen.name === 'rooms' && lastRoom ? JSON.stringify({ name: 'room', id: lastRoom.id }) : JSON.stringify(screen)
  useEffect(() => {
    api.setScreen(shown)
  }, [shown])

  useEffect(() => {
    const open = (link: Link) => {
      api.takeLink()
      setScreen({ name: 'new', mode: 'join', link })
    }
    api.takeLink().then((link) => link && open(link))
    return on<Link>('link', open)
  }, [])

  // A room link opened before signing in is still there after.
  useEffect(() => {
    if (!loggedIn) {
      setLastRoom(null)
      setNicknameSkipped(false)
      setScreen((s) => (s.name === 'new' ? s : { name: 'home' }))
    }
  }, [loggedIn])

  if (!state) return <WindowBar />

  if (!loggedIn) return <Login state={state} roomLink={screen.name === 'new' ? screen.link : undefined} />

  if (state.signing_out) return <Wait>Saindo da conta…</Wait>

  if (!state.account.nickname && !state.account_checked) return <Wait>Abrindo sua conta…</Wait>
  if (!state.account.nickname && !nicknameSkipped)
    return <FirstNickname state={state} onSkip={() => setNicknameSkipped(true)} />

  const section = sectionOf(screen)

  return (
    <Shell state={state} rooms={rooms} section={section} go={setScreen}>
      {screen.name === 'home' && <Home state={state} list={roomList} settled={settled} go={setScreen} />}
      {section === 'rooms' && (
        <Rooms state={state} list={roomList} settled={settled} screen={screen} last={lastRoom} onShown={setLastRoom} go={setScreen} />
      )}
      {screen.name === 'transfers' && <Files shareLink={shareLink} />}
      {screen.name === 'settings' && <Settings state={state} rooms={rooms} />}
    </Shell>
  )
}

function Wait({ children }: { children: ReactNode }) {
  return (
    <Centered>
      <p role="status" className="flex items-center gap-2 text-muted-foreground">
        <Spinner />
        {children}
      </p>
    </Centered>
  )
}
