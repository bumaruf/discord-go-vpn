import { Check, Copy, Link2, LogOut, Pencil, Settings2 } from 'lucide-react'
import { useState } from 'react'
import type { Member, Room, State } from '../api'
import { Avatar } from '../components/Avatar'
import { Button, IconButton } from '../components/Button'
import { cn } from '../components/cn'
import { ErrorLine } from '../components/ErrorLine'
import { RoomLeave } from '../components/RoomLeave'
import { RoomManage } from '../components/RoomManage'
import { RoomSwitch, switchTextColor } from '../components/RoomSwitch'
import { toast } from '../components/toast'
import { useCopy } from '../components/useCopy'
import { invitationText, memberStatuses, myAddress, roomConnection, roomHeading, serviceDown, type MemberStatus } from '../rooms'
import { othersOnline } from '../summary'

/** A room: this PC's address in it, and who is there and how this PC reaches them. */
export function RoomView({
  state,
  room,
  reload,
  onGone,
  onRename,
}: {
  state: State
  room: Room
  reload: () => void
  /** The person left the room or deleted it. */
  onGone: () => void
  /** Goes to where the person changes their nickname. */
  onRename: () => void
}) {
  const [dialog, setDialog] = useState<'' | 'manage' | 'leave'>('')
  const [switchError, setSwitchError] = useState('')
  const { copied, copy } = useCopy()

  const me = state.account.id
  const owner = room.owner_id === me
  const address = myAddress(room, me)
  const nameTaken = room.members.some((m) => m.account_id === me && m.name_taken)
  const connection = roomConnection(room, state)
  const statuses = memberStatuses(room, state)
  const close = () => setDialog('')

  async function invite() {
    if (await copy('invitation', invitationText(room, state.pages))) toast('Convite copiado. Mande para quem quiser chamar.')
  }

  return (
    <section aria-labelledby="room-title" className="flex min-h-0 flex-1 flex-col gap-4">
      <div className="flex flex-none items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-0.5">
          <h1 id="room-title" title={room.name} className="truncate text-xl leading-[26px] font-semibold tracking-[-0.025em]">
            {room.name}
          </h1>
          <p className="truncate text-[13px] leading-[18px] text-muted-foreground">{roomHeading(room, state)}</p>
        </div>
        <div className="flex flex-none items-center gap-1.5">
          <div className="flex items-center">
            <span
              id="room-connection"
              aria-live="polite"
              className={cn('text-[13px] font-medium transition-colors duration-240', switchTextColor[connection.state])}
            >
              {connection.text}
            </span>
            <RoomSwitch room={room} state={state} describedBy="room-connection" onError={setSwitchError} />
          </div>
          <Button onClick={invite} className="px-3.5">
            {copied === 'invitation' ? <Check /> : <Link2 />}
            {copied === 'invitation' ? 'Copiado' : 'Convidar'}
          </Button>
          {owner ? (
            <IconButton variant="outline" size="md" label="Gerenciar a sala" onClick={() => setDialog('manage')}>
              <Settings2 />
            </IconButton>
          ) : (
            <IconButton variant="outline" size="md" label="Sair da sala" onClick={() => setDialog('leave')}>
              <LogOut />
            </IconButton>
          )}
        </div>
      </div>

      <ErrorLine>{switchError}</ErrorLine>

      {address && <MyAddress address={address} state={state} connection={connection} nameTaken={nameTaken} onRename={onRename} />}

      <div className="flex min-h-0 flex-col gap-1">
        <h2 className="mb-0.5 flex-none text-[13px] leading-5 font-medium text-muted-foreground">Quem está aqui</h2>
        <ul className="-m-1 flex min-h-0 flex-col overflow-y-auto p-1 stagger">
          {room.members.map((m, i) => (
            <MemberRow key={m.account_id} member={m} self={m.account_id === me} status={statuses[i]} />
          ))}
        </ul>
        {!othersOnline(room, me) && (
          <div className="mt-1.5 flex flex-none animate-enter items-center justify-between gap-3 rounded-xl border border-dashed border-line-control px-4 py-3.5">
            <span className="flex flex-col">
              <span className="font-medium">Ninguém mais online agora</span>
              <span className="text-xs text-faint">Mande o convite para chamar a galera.</span>
            </span>
            <Button variant="outline" size="sm" onClick={invite}>
              Copiar convite
            </Button>
          </div>
        )}
      </div>

      {dialog === 'manage' && owner && <RoomManage room={room} onChanged={reload} onDeleted={onGone} onClose={close} />}
      {dialog === 'leave' && !owner && <RoomLeave room={room} onLeft={onGone} onClose={close} />}
    </section>
  )
}

/** Copies an address in the room and says whose it is: someone's, or this person's own. */
function useCopyAddress() {
  const { copied, copy } = useCopy()
  async function copyAddress(address: string, nickname?: string) {
    if (await copy('address', address)) toast(nickname ? `IP de ${nickname} copiado: ${address}` : `Seu IP copiado: ${address}`)
  }
  return { copied: copied !== '', copyAddress }
}

type Connection = ReturnType<typeof roomConnection>

function MyAddress({
  address,
  state,
  connection,
  nameTaken,
  onRename,
}: {
  address: string
  state: State
  connection: Connection
  nameTaken: boolean
  onRename: () => void
}) {
  const { copied, copyAddress } = useCopyAddress()
  const live = connection.state === 'on'

  return (
    <div
      className={cn(
        'flex flex-none items-center justify-between gap-4 rounded-[14px] border py-3.5 pr-3.5 pl-[18px] shadow-raised transition-colors duration-300',
        live ? 'border-success-line bg-surface-live' : 'border-line bg-card',
      )}
    >
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="text-xs text-muted-foreground">Seu IP nesta sala</span>
        <span
          className={cn(
            'selectable font-mono text-2xl font-medium tracking-[-0.01em] transition-colors duration-300',
            !live && 'text-faint',
          )}
        >
          {address}
        </span>
        <span className="text-xs text-faint">
          <AddressHint state={nameTaken ? { ...state, host_name: undefined } : state} connection={connection} />
          {state.host_name && !nameTaken && (
            <button
              type="button"
              aria-label="Mudar meu apelido"
              title="Mudar meu apelido"
              onClick={onRename}
              className="-my-1 ml-0.5 inline-flex rounded-md p-1 align-middle press hover:bg-surface-hover hover:text-foreground"
            >
              <Pencil className="size-3" />
            </button>
          )}
        </span>
        {nameTaken && (
          <span className="text-xs text-warning">
            <span className="font-mono wrap-anywhere">{state.host_name}</span> é de quem chegou antes nesta sala.{' '}
            <button type="button" onClick={onRename} className="rounded-sm underline underline-offset-2 hover:text-foreground">
              Mudar meu apelido
            </button>
          </span>
        )}
      </div>
      <Button
        variant="outline"
        className="px-3.5"
        onClick={() => copyAddress(address)}
      >
        {copied ? <Check /> : <Copy />}
        {copied ? 'Copiado' : 'Copiar IP'}
      </Button>
    </div>
  )
}

function AddressHint({ state, connection }: { state: State; connection: Connection }) {
  const { host_name } = state
  const name = host_name && <span className="selectable font-mono wrap-anywhere text-muted-foreground">{host_name}</span>
  const networkOff = state.network.state === 'off' && connection.state === 'connecting'
  if (serviceDown(state) || networkOff)
    return <>Sem a rede das salas, ninguém alcança este IP{name && <> nem {name}</>}.</>
  switch (connection.state) {
    case 'off':
      return <>Ligue a sala para alcançarem você neste IP{name && <> ou em {name}</>}.</>
    case 'connecting':
      return <>{connection.detail}{name && <> · {name}</>}</>
    case 'on':
      return <>Passe este IP{name && <>, ou {name},</>} para entrarem no seu jogo.</>
  }
}

const statusLook: Record<MemberStatus['kind'], { dot: string; text: string }> = {
  self: { dot: 'bg-disabled', text: 'text-faint' },
  online: { dot: 'bg-success', text: 'text-success' },
  direct: { dot: 'bg-success', text: 'text-success' },
  relay: { dot: 'bg-warning', text: 'text-warning' },
  switched_off: { dot: 'border-[1.5px] border-muted-foreground bg-background', text: 'text-muted-foreground' },
  offline: { dot: 'bg-idle', text: 'text-faint' },
}

function MemberRow({ member, self, status }: { member: Member; self: boolean; status: MemberStatus }) {
  const { copied, copyAddress } = useCopyAddress()
  const look = statusLook[status.kind]
  const { nickname, address } = member

  return (
    <li className="flex h-[46px] flex-none items-center gap-3 rounded-[10px] pr-1.5 pl-2 hover:bg-card">
      <Avatar nickname={nickname} self={self} className={cn('size-[30px] text-xs', !self && !status.online && 'text-faint')}>
        <span
          className={cn(
            'absolute -right-px -bottom-px size-[9px] rounded-full shadow-[0_0_0_2px_var(--background)]',
            status.online ? 'bg-success' : look.dot,
          )}
        />
      </Avatar>
      <span className="flex min-w-0 flex-1 items-baseline gap-2 whitespace-nowrap">
        <span title={nickname} className={cn('truncate font-medium', !status.online && 'text-muted-foreground')}>
          {nickname}
        </span>
        <span className="flex-none text-xs text-faint">
          {[self && 'você', member.owner && 'dono'].filter(Boolean).join(' · ')}
        </span>
      </span>
      <span className="selectable w-[104px] flex-none font-mono text-xs text-muted-foreground">{address}</span>
      <span className={cn('flex w-[92px] flex-none items-center gap-1.5 text-xs', look.text)}>
        <span aria-hidden className={cn('size-[7px] flex-none rounded-full', look.dot)} />
        {status.text}
      </span>
      <IconButton
        label={self ? `Copiar o seu IP, ${address}` : `Copiar o IP de ${nickname}, ${address}`}
        title="Copiar IP"
        onClick={() => copyAddress(address, self ? undefined : nickname)}
      >
        {copied ? <Check className="text-success" /> : <Copy />}
      </IconButton>
    </li>
  )
}
