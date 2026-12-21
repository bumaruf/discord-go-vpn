import { Check, Copy, KeyRound, Plus, Smartphone, Upload } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import type { Room, State } from '../api'
import type { Screen } from '../App'
import { Button, IconButton } from '../components/Button'
import { cn } from '../components/cn'
import { DiscordCard } from '../components/DiscordCard'
import { LoginQRDialog } from '../components/LoginQRDialog'
import { NetworkNotice } from '../components/NetworkNotice'
import { RoomsError } from '../components/RoomsError'
import { RoomSwitch } from '../components/RoomSwitch'
import type { SwitchState } from '../components/Switch'
import { toast } from '../components/toast'
import { useCopy } from '../components/useCopy'
import { useLasting } from '../components/useLasting'
import { useTunnel } from '../components/useTunnel'
import { headline, type HeadlineTone } from '../home'
import { myAddress, roomConnection, roomSummary, serviceDown } from '../rooms'
import type { RoomList } from '../store'

// The app looks for the service every 3 s, which restarts into an update, and brings the rooms
// network up a moment after finding it.
const settleMs = 4500

/** What is on, in one sentence, and the switches: Discord's tunnel and one per room. */
export function Home({ state, list, go }: { state: State; list: RoomList; go: (s: Screen) => void }) {
  const { rooms, error, reload } = list
  const { tunnel, turn } = useTunnel(state)
  const [phoneLogin, setPhoneLogin] = useState(false)
  const { text, tone, live } = headline(state, tunnel, rooms)

  const network = state.network.state
  const down = serviceDown(state)
  const roomsWanted = rooms?.some((r) => !state.rooms_off.includes(r.id)) ?? false
  const networkOff = useLasting(network === 'off' && roomsWanted, settleMs)
  const missing = useLasting(down, settleMs)

  return (
    // No height of its own, so the rooms scroll here and not the whole screen.
    <div className="flex min-h-0 flex-[1_1_0px] flex-col gap-3.5 pt-0.5">
      <div className="flex flex-none items-center justify-between gap-4">
        <h1
          aria-live="polite"
          className="flex min-w-0 items-center gap-2.5 text-lg leading-6 font-semibold tracking-[-0.02em]"
        >
          <LiveDot color={headlineDot[tone]} live={live} className="size-2" />
          <span className="truncate">{text}</span>
        </h1>
        <div className="flex flex-none gap-2">
          <Button variant="outline" size="sm" onClick={() => go({ name: 'transfers' })}>
            <Upload />
            Enviar arquivo
          </Button>
          <Button variant="outline" size="sm" onClick={() => setPhoneLogin(true)}>
            <Smartphone />
            Entrar no celular
          </Button>
        </div>
      </div>

      {((down && state.service_stopped) || missing || networkOff) && <NetworkNotice state={state} />}

      <DiscordCard state={state} tunnel={tunnel} turn={turn} />

      {network === 'unavailable' ? (
        <Hint title="Este servidor está sem salas">
          Quem cuida dele ainda não ligou as salas. O túnel do Discord funciona normalmente.
        </Hint>
      ) : (
        <>
          {error && <RoomsError error={error} onRetry={reload} />}
          {rooms?.length === 0 && (
            <Hint
              title="Nenhuma sala ainda"
              actions={
                <>
                  <Button size="sm" onClick={() => go({ name: 'new', mode: 'create' })}>
                    <Plus />
                    Criar sala
                  </Button>
                  <Button variant="outline" size="sm" onClick={() => go({ name: 'new', mode: 'join' })}>
                    <KeyRound />
                    Entrar com código
                  </Button>
                </>
              }
            >
              Uma sala é uma rede só sua com os amigos, para jogar junto como se estivessem na mesma casa.
            </Hint>
          )}
          {rooms && rooms.length > 0 && (
            <section aria-labelledby="home-rooms" className="flex min-h-0 flex-col gap-1.5">
              <div className="flex flex-none items-baseline justify-between px-1">
                <h2 id="home-rooms" className="text-[13px] leading-5 font-medium text-muted-foreground">
                  Suas salas
                </h2>
                <span className="text-xs text-faint">Ligue só as que for usar agora</span>
              </div>
              {/* The negative margin leaves the focus ring room inside the scrolling box. */}
              <ul
                className={cn(
                  '-m-1 flex min-h-0 flex-col gap-1.5 overflow-y-auto p-1 transition-opacity duration-320 stagger',
                  down && 'locked',
                )}
              >
                {rooms.map((r) => (
                  <RoomRow key={r.id} room={r} state={state} open={() => go({ name: 'room', id: r.id })} />
                ))}
              </ul>
            </section>
          )}
        </>
      )}

      {phoneLogin && <LoginQRDialog server={state.server} onClose={() => setPhoneLogin(false)} />}
    </div>
  )
}

const headlineDot: Record<HeadlineTone, string> = {
  success: 'bg-success',
  warning: 'bg-warning',
  destructive: 'bg-destructive',
  muted: 'bg-disabled',
}

const roomLooks: Record<Exclude<SwitchState, 'error'>, { row: string; dot: string; text: string }> = {
  off: { row: 'border-muted bg-surface-inset', dot: 'bg-idle', text: 'text-muted-foreground' },
  connecting: { row: 'border-muted bg-surface-inset', dot: 'bg-warning', text: 'text-warning' },
  on: { row: 'border-success-line bg-surface-live', dot: 'bg-success', text: 'text-success' },
}

function RoomRow({ room, state, open }: { room: Room; state: State; open: () => void }) {
  const [error, setError] = useState('')
  const { copied, copy } = useCopy()
  const me = state.account.id
  const people = roomSummary(room, me)
  const connection = roomConnection(room, state)
  const look = roomLooks[connection.state]
  const address = myAddress(room, me)
  const detail = error || connection.detail

  async function copyAddress(ip: string) {
    if (await copy('address', ip)) toast(`Seu IP em ${room.name} copiado: ${ip}`)
  }

  return (
    <li
      className={cn(
        'flex h-15 flex-none items-center gap-4 rounded-[14px] border pr-3 pl-4 shadow-raised transition-colors duration-320 ease-out-soft',
        look.row,
      )}
    >
      <div className="flex w-[220px] flex-none flex-col items-start">
        <button
          type="button"
          title={room.name}
          onClick={open}
          className="max-w-full truncate rounded-sm leading-[18px] font-medium decoration-disabled underline-offset-3 press hover:underline"
        >
          {room.name}
        </button>
        <span title={people.text} className="flex max-w-full items-center gap-1.5 text-xs leading-4 text-faint">
          <span aria-hidden className={cn('size-1.5 flex-none rounded-full', people.online ? 'bg-success' : 'bg-idle')} />
          <span className="truncate">{people.text}</span>
        </span>
      </div>
      <div className="flex min-w-0 flex-1 flex-col">
        <span
          className={cn(
            'flex items-center gap-[7px] text-[13px] leading-[18px] font-medium transition-colors duration-240',
            look.text,
          )}
        >
          <LiveDot color={look.dot} live={connection.state === 'connecting'} className="size-[7px]" />
          {connection.text}
        </span>
        <span
          role={error ? 'alert' : undefined}
          title={detail}
          className={cn('truncate text-xs leading-4', error ? 'text-danger' : 'text-faint')}
        >
          {detail}
        </span>
      </div>
      {connection.state === 'on' && address && (
        <div className="flex flex-none animate-enter items-center gap-1">
          <div className="flex flex-col items-end">
            <span className="text-[11px] leading-[14px] text-faint">seu IP</span>
            <span className="selectable font-mono text-[13px] leading-[18px]">{address}</span>
          </div>
          <IconButton label={`Copiar seu IP em ${room.name}, ${address}`} title="Copiar IP" onClick={() => copyAddress(address)}>
            {copied ? <Check className="text-success" /> : <Copy />}
          </IconButton>
        </div>
      )}
      <RoomSwitch room={room} state={state} onError={setError} />
    </li>
  )
}

/** Takes the place of the room list when there is none. */
function Hint({ title, actions, children }: { title: string; actions?: ReactNode; children: ReactNode }) {
  return (
    <section
      aria-label={title}
      className="flex flex-none animate-enter items-center gap-4 rounded-[14px] border border-dashed border-line-control py-3.5 pr-3.5 pl-4"
    >
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="font-medium">{title}</span>
        <span className="text-[13px] leading-[18px] text-pretty text-muted-foreground">{children}</span>
      </div>
      {actions && <div className="flex flex-none gap-2">{actions}</div>}
    </section>
  )
}

function LiveDot({ color, live, className }: { color: string; live: boolean; className: string }) {
  return (
    <span aria-hidden className={cn('relative flex-none rounded-full transition-colors duration-300', color, className)}>
      {live && <span className={cn('absolute inset-0 animate-gv-ping rounded-full', color)} />}
    </span>
  )
}
