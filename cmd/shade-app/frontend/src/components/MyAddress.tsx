import { Check, Copy, Pencil } from 'lucide-react'
import { useRef, useState, type ComponentProps, type ReactNode, type Ref } from 'react'
import { flushSync } from 'react-dom'
import type { Room, State } from '../api'
import { myAddress, nameTaken, roomConnection, serviceDown } from '../rooms'
import { Button } from './Button'
import { cn } from './cn'
import { NicknameEditor } from './NicknameField'
import { CutText } from './Tip'
import { useCopyAddress } from './useCopyAddress'

/** How friends reach this person in the room: by name, which they edit right here, or by IP. */
export function MyAddress({ state, room }: { state: State; room: Room }) {
  const [editing, setEditing] = useState(false)
  const editButton = useRef<HTMLButtonElement>(null)
  const taken = nameTaken(room, state.account)
  const live = roomConnection(room, state).state === 'on'

  function close() {
    flushSync(() => setEditing(false))
    editButton.current?.focus()
  }

  return (
    <div
      className={cn(
        'grid flex-none rounded-[14px] border pt-2.5 pr-3.5 pb-0.5 pl-[18px] shadow-raised transition-colors duration-300',
        live ? 'border-success-line bg-surface-live' : 'border-line bg-card',
      )}
    >
      {/* Stays under the editor, which takes its place, so the card keeps its size. */}
      <div inert={editing} className={cn('col-start-1 row-start-1 flex min-w-0 flex-col', editing && 'invisible')}>
        <Addresses state={state} room={room} taken={taken} live={live} editButton={editButton} onEdit={() => setEditing(true)} />
      </div>
      {editing && (
        <div className="col-start-1 row-start-1 min-w-0">
          <NicknameEditor state={state} takenIn={taken ? [room.name] : []} onClose={close} />
        </div>
      )}
    </div>
  )
}

function Addresses({
  state,
  room,
  taken,
  live,
  editButton,
  onEdit,
}: {
  state: State
  room: Room
  taken: boolean
  live: boolean
  editButton: Ref<HTMLButtonElement>
  onEdit: () => void
}) {
  const { copied, copyAddress } = useCopyAddress()
  const address = myAddress(room, state.account.id)
  // Someone else answers to a taken name, so it is not one to pass on.
  const name = taken ? undefined : state.host_name

  const copyIP = address && (
    <CopyButton
      text="Copiar IP"
      copied={copied === address}
      variant={name ? 'ghost' : 'outline'}
      size={name ? 'xs' : 'sm'}
      className={cn(name && 'text-muted-foreground')}
      onClick={() => copyAddress(address, 'Seu IP')}
    />
  )

  if (!name)
    return (
      <>
        <Hint title="Seu IP nesta sala">{address && reachHint(state, room)}</Hint>
        <AddressLine text={address ?? 'ainda sem IP'} live={live}>
          {copyIP}
        </AddressLine>
        <Footer>
          <p className={cn('min-w-0 flex-1 text-xs leading-4 text-pretty', taken ? 'text-warning' : 'text-muted-foreground')}>
            {taken ? (
              <>
                Nesta sala, <span className="font-mono wrap-anywhere">{state.host_name}</span> é de quem chegou antes: só o IP
                leva até você.
              </>
            ) : (
              'Escolha um apelido e os amigos entram pelo seu nome.'
            )}
          </p>
          <Button ref={editButton} variant="outline" size="xs" onClick={onEdit}>
            <Pencil />
            {state.account.nickname ? 'Mudar meu apelido' : 'Escolher apelido'}
          </Button>
        </Footer>
      </>
    )

  return (
    <>
      <Hint title="Seu nome nesta sala">{reachHint(state, room)}</Hint>
      <AddressLine text={name} live={live}>
        {/* As wide as "Copiado", or a long name would shrink for a moment. */}
        <CopyButton
          text="Copiar"
          copied={copied === name}
          size="sm"
          className="min-w-[102px]"
          aria-label={`Copiar ${name}`}
          onClick={() => copyAddress(name, 'Seu nome')}
        />
        <Button ref={editButton} variant="outline" size="sm" aria-label="Editar meu nome" onClick={onEdit}>
          <Pencil />
          Editar
        </Button>
      </AddressLine>
      <Footer>
        <p className="flex min-w-0 flex-1 items-baseline gap-2 text-xs text-faint">
          {address ? (
            <>
              IP
              <span className="selectable font-mono text-sm text-muted-foreground">{address}</span>
              <CutText>para jogos que só aceitam números</CutText>
            </>
          ) : (
            'Você ainda não tem um IP nesta sala.'
          )}
        </p>
        {copyIP}
      </Footer>
    </>
  )
}

function CopyButton({ text, copied, ...props }: ComponentProps<typeof Button> & { text: string; copied: boolean }) {
  return (
    <Button variant="outline" {...props}>
      {copied ? <Check /> : <Copy />}
      {copied ? 'Copiado' : text}
    </Button>
  )
}

function Hint({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <p className="text-[13px] leading-[18px] text-muted-foreground">
      {title}
      {children && <span className="text-xs text-faint"> · {children}</span>}
    </p>
  )
}

// Geist Mono's characters are 0.6em wide.
const charWidth = 0.6

/** What to pass on, in the largest type that shows all of it, and its buttons. The heights are the TextField's. */
function AddressLine({ text, live, children }: { text: string; live: boolean; children: ReactNode }) {
  return (
    <div className="mt-1.5 flex h-10 items-center gap-2">
      <span className="@container min-w-0 flex-1">
        <span
          style={{ fontSize: `min(26px, calc(100cqi / ${text.length * charWidth}))` }}
          className={cn(
            'selectable block font-mono leading-10 font-medium tracking-[-0.01em] whitespace-nowrap transition-colors duration-300',
            !live && 'text-faint',
          )}
        >
          {text}
        </span>
      </span>
      {children}
    </div>
  )
}

function Footer({ children }: { children: ReactNode }) {
  return <div className="mt-1.5 flex min-h-[38px] items-center gap-3 border-t border-line">{children}</div>
}

/** What the person's address is good for now. */
function reachHint(state: State, room: Room): string {
  const connection = roomConnection(room, state)
  const networkOff = state.network.state === 'off' && connection.state === 'connecting'
  if (serviceDown(state) || networkOff) return 'Sem a rede das salas, ninguém alcança você'
  switch (connection.state) {
    case 'off':
      return 'Ligue a sala para alcançarem você'
    case 'connecting':
      return connection.detail
    case 'on':
      return 'Passe aos amigos para entrarem no seu jogo'
  }
}
