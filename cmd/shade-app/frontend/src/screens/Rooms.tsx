import { KeyRound, Plus } from 'lucide-react'
import { useEffect, useRef } from 'react'
import type { Room, State } from '../api'
import type { Screen } from '../App'
import { Button, IconButton } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { NetworkNotice, NoRoomsOnServer } from '../components/NetworkNotice'
import { Notice } from '../components/Notice'
import { RoomCard } from '../components/RoomCard'
import { toast } from '../components/toast'
import { shownRoom } from '../rooms'
import { NewRoom } from './NewRoom'
import { RoomView } from './RoomView'

/** The rooms on the left and the chosen one beside them; creating and joining open over both. */
export function Rooms({
  state,
  rooms,
  error,
  reload,
  screen,
  chosen,
  go,
}: {
  state: State
  rooms: Room[] | null
  error: string
  reload: () => Promise<void>
  screen: Screen
  chosen: string
  go: (s: Screen) => void
}) {
  const room = shownRoom(rooms, chosen)
  const expectGone = useGoneNotice(rooms, room)
  const pick = (id: string) => go({ name: 'room', id })
  const create = () => go({ name: 'new', mode: 'create' })
  const join = () => go({ name: 'new', mode: 'join' })

  return (
    <>
      {state.network.state === 'unavailable' ? (
        <div className="flex h-full">
          <NoRoomsOnServer />
        </div>
      ) : (
        <div className="grid h-full grid-cols-[216px_minmax(0,1fr)]">
          <nav
            aria-label="Suas salas"
            className="flex min-h-0 flex-col gap-1.5 border-r border-line-faint bg-surface-sunken px-2.5 pt-3.5 pb-4"
          >
            <div className="flex flex-none items-center justify-between pr-0.5 pl-2.5">
              <h2 className="text-[13px] leading-5 font-medium text-muted-foreground">Suas salas</h2>
              <IconButton label="Criar sala" onClick={create} className="text-foreground [&_svg]:size-[17px]">
                <Plus />
              </IconButton>
            </div>
            {rooms?.length === 0 && <p className="px-2.5 py-1 text-xs text-faint">Suas salas aparecem aqui.</p>}
            {/* The negative margin leaves the focus ring room inside the scrolling box. */}
            <ul className="-m-1 flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto p-1 stagger">
              {rooms?.map((r) => (
                <li key={r.id} className="flex-none">
                  <RoomCard room={r} me={state.account.id} current={r.id === room?.id} onPick={() => pick(r.id)} />
                </li>
              ))}
            </ul>
            <button
              type="button"
              onClick={join}
              className="mt-1.5 flex h-10 flex-none items-center gap-2.5 rounded-[10px] border border-dashed border-line-control px-2.5 text-[13px] font-medium press hover:bg-surface-hover"
            >
              <KeyRound className="size-[15px] text-muted-foreground" />
              Entrar com código
            </button>
          </nav>

          <div className="mx-auto flex min-h-0 w-full max-w-[720px] flex-col gap-4 px-6 pt-[18px] pb-5">
            <NetworkNotice state={state} />
            {error && (
              <Notice
                tone="danger"
                title="Não deu para atualizar as salas"
                action={
                  <Button variant="outline" size="sm" onClick={reload}>
                    Tentar de novo
                  </Button>
                }
              >
                {error}
              </Notice>
            )}
            {rooms?.length === 0 && (
              <EmptyState
                title="Nenhuma sala ainda"
                actions={
                  <>
                    <Button onClick={create}>
                      <Plus />
                      Criar sala
                    </Button>
                    <Button variant="outline" onClick={join}>
                      Entrar com código
                    </Button>
                  </>
                }
              >
                Uma sala é uma rede só sua com os amigos: cada um ganha um IP para jogar junto como se estivesse na mesma
                casa.
              </EmptyState>
            )}
            {room && (
              <RoomView
                key={room.id}
                state={state}
                room={room}
                reload={reload}
                onGone={() => {
                  expectGone(room.id)
                  reload()
                }}
              />
            )}
          </div>
        </div>
      )}

      {screen.name === 'new' && (
        <NewRoom
          key={screen.mode + (screen.link?.code ?? '')}
          initial={screen}
          state={state}
          onClose={() => go({ name: 'rooms' })}
          onEntered={async (entered) => {
            await reload()
            pick(entered.id)
          }}
        />
      )}
    </>
  )
}

/**
 * Tells the person when the room on screen is no longer theirs: deleted, or they were taken out.
 * The returned function names a room they leave or delete themselves, which needs no telling.
 */
function useGoneNotice(rooms: Room[] | null, shown: Room | null): (id: string) => void {
  const last = useRef<Room | null>(null)
  const expected = useRef('')
  useEffect(() => {
    const before = last.current
    last.current = shown
    if (!before || !rooms || before.id === expected.current || rooms.some((r) => r.id === before.id)) return
    toast(`Você não está mais em ${before.name}`, 'news')
  }, [rooms, shown])
  return (id) => {
    expected.current = id
  }
}
