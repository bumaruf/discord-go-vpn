import { Check, Copy, House, Link2, LogOut, Server, Settings2, Zap } from 'lucide-react'
import { useRef, useState, type ReactNode } from 'react'
import type { Member, Room, State } from '../api'
import { Avatar } from '../components/Avatar'
import { Button, IconButton } from '../components/Button'
import { cn } from '../components/cn'
import { ErrorLine } from '../components/ErrorLine'
import { MyAddress } from '../components/MyAddress'
import { RoomLeave } from '../components/RoomLeave'
import { RoomManage } from '../components/RoomManage'
import { RoomSwitch, switchTextColor } from '../components/RoomSwitch'
import { Spinner } from '../components/Spinner'
import { CutText, Tip, useTip } from '../components/Tip'
import { toast } from '../components/toast'
import { useCopy } from '../components/useCopy'
import { useCopyAddress } from '../components/useCopyAddress'
import { useRoomName } from '../components/useRoomName'
import { invitationText, memberStatuses, pathMix, roomConnection, roomHeading, type MemberStatus } from '../rooms'

/** A room: this PC's address in it, and who is there and how this PC reaches them. */
export function RoomView({
  state,
  room,
  onChanged,
  onGone,
}: {
  state: State
  room: Room
  onChanged: (room: Room) => void
  /** The person left the room or deleted it. */
  onGone: () => void
}) {
  const [dialog, setDialog] = useState<'' | 'manage' | 'leave'>('')
  const [switchError, setSwitchError] = useState('')
  const { copied, copy } = useCopy()
  // Outlives the drawer, which may close and open again with a change on its way.
  const changes = useRef(Promise.resolve())

  const me = state.account.id
  const owner = room.owner_id === me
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
          <h1 id="room-title" className="text-xl leading-[26px] font-semibold tracking-[-0.025em]">
            <CutText>{room.name}</CutText>
          </h1>
          <p className="text-[13px] leading-[18px] text-muted-foreground">
            <CutText>{roomHeading(room, state)}</CutText>
          </p>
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

      <MyAddress state={state} room={room} />

      <div className="flex min-h-0 flex-col gap-1">
        <div className="mb-0.5 flex flex-none items-baseline justify-between gap-3 leading-5">
          <h2 className="text-[13px] font-medium text-muted-foreground">Quem está aqui</h2>
          <p className="min-w-0 text-xs text-faint">
            <CutText>{pathMix(statuses)}</CutText>
          </p>
        </div>
        <ul className="-m-1 flex min-h-0 flex-col overflow-y-auto p-1 stagger">
          {room.members.map((m, i) => (
            <MemberRow key={m.account_id} member={m} self={m.account_id === me} status={statuses[i]} />
          ))}
        </ul>
      </div>

      {dialog === 'manage' && owner && <RoomManage room={room} queue={changes} onChanged={onChanged} onDeleted={onGone} onClose={close} />}
      {dialog === 'leave' && !owner && <RoomLeave room={room} onLeft={onGone} onClose={close} />}
    </section>
  )
}

const statusLook: Record<MemberStatus['kind'], { dot: string; text: string; icon?: ReactNode }> = {
  self: { dot: 'bg-disabled', text: 'text-faint' },
  online: { dot: 'bg-success', text: 'text-success' },
  lan: { dot: 'bg-success', text: 'text-success', icon: <House /> },
  internet: { dot: 'bg-success', text: 'text-download', icon: <Zap /> },
  trying: { dot: 'bg-success', text: 'text-muted-foreground', icon: <Spinner /> },
  server: { dot: 'bg-success', text: 'text-warning', icon: <Server /> },
  switched_off: { dot: 'border-[1.5px] border-muted-foreground bg-background', text: 'text-muted-foreground' },
  offline: { dot: 'bg-idle', text: 'text-faint' },
}

function MemberRow({ member, self, status }: { member: Member; self: boolean; status: MemberStatus }) {
  const { copied, copyAddress } = useCopyAddress()
  const copyTip = useTip('Copiar IP')
  const look = statusLook[status.kind]
  const { nickname, address } = member
  const roomName = useRoomName(nickname)
  const name = member.name_taken ? '' : roomName
  const whose = (what: string) => (self ? `o seu ${what}` : `o ${what} de ${nickname}`)
  const copyIP = () => copyAddress(address, self ? 'Seu IP' : `IP de ${nickname}`)

  return (
    <li className="flex h-10 flex-none items-center gap-3 rounded-[10px] pr-1.5 pl-2 hover:bg-card">
      <Avatar nickname={nickname} self={self} className={cn('size-[30px] text-xs', !self && !status.online && 'text-faint')}>
        <span
          className={cn(
            'absolute -right-px -bottom-px size-[9px] rounded-full shadow-[0_0_0_2px_var(--background)]',
            self && status.online ? 'bg-success' : look.dot,
          )}
        />
      </Avatar>
      <span className="flex min-w-0 flex-1 items-baseline gap-2 whitespace-nowrap">
        <CutText className={cn('font-medium', !status.online && 'text-muted-foreground')}>{nickname}</CutText>
        <span className="flex-none text-xs text-faint">
          {[self && 'você', member.owner && 'dono'].filter(Boolean).join(' · ')}
        </span>
      </span>
      <span className="w-[104px] flex-none font-mono text-xs text-muted-foreground">
        {name ? (
          <button
            type="button"
            aria-label={`Copiar ${whose('IP')}, ${address}`}
            onClick={copyIP}
            {...copyTip.on}
            className={cn(
              '-mx-1.5 rounded-md px-1.5 py-1 press hover:bg-surface-hover hover:text-foreground',
              copied === address && 'text-success',
            )}
          >
            {address}
            {copyTip.tip}
          </button>
        ) : (
          <span className="selectable">{address}</span>
        )}
      </span>
      <span className={cn('w-[124px] flex-none text-xs', look.text)}>
        {status.help ? (
          <Tip text={status.help} className="inline-flex items-center gap-1.5 rounded-sm [&_svg]:size-[13px]">
            {look.icon}
            {status.text}
          </Tip>
        ) : (
          <span className="flex items-center gap-1.5">
            <span aria-hidden className={cn('mx-[3px] size-[7px] flex-none rounded-full', look.dot)} />
            {status.text}
          </span>
        )}
      </span>
      <IconButton
        label={name ? `Copiar ${whose('nome')}, ${name}` : `Copiar ${whose('IP')}, ${address}`}
        tip={`Copiar ${name || 'IP'}`}
        onClick={() => (name ? copyAddress(name, self ? 'Seu nome' : `Nome de ${nickname}`) : copyIP())}
      >
        {copied === (name || address) ? <Check className="text-success" /> : <Copy />}
      </IconButton>
    </li>
  )
}
