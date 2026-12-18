import { Check, Copy, Crown, Link2, LogOut, RefreshCw, Settings2, Trash2, UserMinus } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { api, errorText, type Member, type Room, type State } from '../api'
import type { Screen } from '../App'
import { Limits } from '../components/Limits'
import { NetworkBanner } from '../components/NetworkBanner'
import { PageHeader } from '../components/PageHeader'
import { useCopy } from '../components/useCopy'
import { Avatar, Button, Card, CardHeader, cn, Dot, ErrorText, Field, Input } from '../components/ui'
import { showCode } from '../format'
import { canLeave, inviteText, memberConnection, roomLink, roomMeta, type Connection } from '../rooms'

type Run = (action: () => Promise<unknown>, after?: () => void) => Promise<void>

// The member table's columns: name, address, connection, the owner's actions.
const columns = 'grid grid-cols-[minmax(0,1fr)_96px_104px_64px] items-center gap-x-3 px-4'

export function RoomView({
  state,
  room,
  loaded,
  reload,
  go,
}: {
  state: State
  room: Room | null
  loaded: boolean
  reload: () => void
  go: (s: Screen) => void
}) {
  const [managing, setManaging] = useState(false)
  const [error, setError] = useState('')
  const { copied, copy } = useCopy()
  const back = { label: 'Salas', onClick: () => go({ name: 'rooms' }) }

  if (!room) return <PageHeader back={back} title={loaded ? 'Você não está mais nesta sala.' : ''} />

  const me = state.account.id
  const owner = room.owner_id === me
  const mine = room.members.find((m) => m.account_id === me)
  const online = room.members.filter((m) => m.online).length
  const direct = state.network.direct ?? []
  const id = room.id
  const link = roomLink(state.pages, room.code)

  async function run(action: () => Promise<unknown>, after?: () => void) {
    setError('')
    try {
      await action()
      reload()
      after?.()
    } catch (err) {
      setError(errorText(err))
    }
  }

  return (
    <>
      <PageHeader
        back={back}
        title={room.name}
        description={<span className="font-mono text-xs">{roomMeta(room, me)}</span>}
        actions={
          <>
            {owner && (
              <Button variant="outline" onClick={() => setManaging(!managing)}>
                <Settings2 />
                Gerenciar
              </Button>
            )}
            {canLeave(room, me) && (
              <Button variant="destructive" onClick={() => run(() => api.leaveRoom(id), () => go({ name: 'rooms' }))}>
                <LogOut />
                Sair da sala
              </Button>
            )}
            <Button onClick={() => copy('invite', inviteText(room, state.pages))}>
              {copied === 'invite' ? <Check /> : <Link2 />}
              {copied === 'invite' ? 'Convite copiado' : 'Convidar'}
            </Button>
          </>
        }
      />

      <ErrorText>{error}</ErrorText>
      <NetworkBanner state={state} />
      {managing && owner && <Manage room={room} run={run} onDeleted={() => go({ name: 'rooms' })} />}

      <div className="grid grid-cols-[minmax(0,1fr)_232px] items-start gap-4">
        <Card className="overflow-hidden">
          <CardHeader
            title={`Membros · ${online} de ${room.max_members} online`}
            action={
              <span className="flex items-center gap-3 text-xs text-muted-foreground">
                <span className="flex items-center gap-1.5">
                  <Dot tone="success" /> direto
                </span>
                <span className="flex items-center gap-1.5">
                  <Dot tone="warning" /> via servidor
                </span>
              </span>
            }
          />
          <div className={cn(columns, 'h-[30px] text-xs text-muted-foreground')}>
            <span>Nome</span>
            <span>IP na sala</span>
            <span>Conexão</span>
            <span />
          </div>
          <ul>
            {room.members.map((m) => (
              <MemberRow
                key={m.account_id}
                member={m}
                me={m.account_id === me}
                connection={memberConnection(m, me, direct)}
                ownerView={owner}
                onKick={() => run(() => api.kickMember(id, m.account_id))}
                onTransfer={() => run(() => api.transferRoom(id, m.account_id))}
              />
            ))}
          </ul>
        </Card>

        <div className="flex flex-col gap-3">
          <Card className="flex flex-col gap-1.5 px-4 py-3.5">
            <span className="text-[13px] leading-[18px] text-muted-foreground">Seu IP nesta sala</span>
            <button
              type="button"
              aria-label={mine && `Copiar ${mine.address}`}
              onClick={() => mine && copy('ip', mine.address)}
              className="flex items-center gap-2 self-start font-mono text-xl leading-7 font-medium"
            >
              {mine?.address ?? '—'}
              {copied === 'ip' ? (
                <Check className="size-[15px] text-success" />
              ) : (
                <Copy className="size-[15px] text-muted-foreground" />
              )}
            </button>
            <span className="text-xs text-muted-foreground">
              É este endereço que os outros usam para entrar no seu jogo.
              {state.host_name && ` Também vale ${state.host_name}.`}
            </span>
          </Card>
          <Card className="flex flex-col gap-2 px-4 py-3.5">
            <span className="text-[13px] leading-[18px] text-muted-foreground">Código da sala</span>
            <span className="selectable font-mono text-[26px] leading-8 font-semibold tracking-[0.12em]">
              {showCode(room.code)}
            </span>
            <Button variant="outline" onClick={() => copy('link', link || showCode(room.code))}>
              {copied === 'link' ? <Check /> : <Link2 />}
              {link ? 'Copiar link' : 'Copiar código'}
            </Button>
          </Card>
        </div>
      </div>
    </>
  )
}

const connectionStyle: Record<Connection['kind'], { tone?: 'success' | 'warning'; color: string }> = {
  self: { color: 'text-muted-foreground' },
  offline: { color: 'text-muted-foreground' },
  direct: { tone: 'success', color: 'text-success' },
  relay: { tone: 'warning', color: 'text-warning' },
}

function MemberRow({
  member,
  me,
  connection,
  ownerView,
  onKick,
  onTransfer,
}: {
  member: Member
  me: boolean
  connection: Connection
  ownerView: boolean
  onKick: () => void
  onTransfer: () => void
}) {
  const [confirm, setConfirm] = useState<'' | 'kick' | 'transfer'>('')
  const style = connectionStyle[connection.kind]

  return (
    <li className={cn(columns, 'h-11 border-t border-muted')}>
      <span className="flex min-w-0 items-center gap-2 whitespace-nowrap">
        <Avatar name={member.nickname} dim={!member.online} />
        <span className={cn('truncate', !member.online && 'text-muted-foreground')}>{member.nickname}</span>
        {(me || member.owner) && (
          <span className="text-xs text-muted-foreground">
            {[me && 'você', member.owner && 'dono'].filter(Boolean).join(' · ')}
          </span>
        )}
      </span>
      {confirm === '' ? (
        <>
          <span className="selectable font-mono text-xs">{member.address}</span>
          <span className={cn('flex items-center gap-1.5 text-[13px]', style.color)}>
            {style.tone && <Dot tone={style.tone} />}
            {connection.text}
          </span>
          <span className="flex justify-end gap-0.5">
            {ownerView && !me && (
              <>
                <IconAction
                  label={`Passar a sala para ${member.nickname}`}
                  title="Passar a sala"
                  onClick={() => setConfirm('transfer')}
                >
                  <Crown />
                </IconAction>
                <IconAction
                  label={`Tirar ${member.nickname} da sala`}
                  title="Tirar da sala"
                  onClick={() => setConfirm('kick')}
                >
                  <UserMinus />
                </IconAction>
              </>
            )}
          </span>
        </>
      ) : (
        // The confirmation takes the row's other columns, which are too narrow for its buttons.
        <span className="col-span-3 flex justify-end gap-1">
          <Button
            variant={confirm === 'kick' ? 'destructive' : 'default'}
            onClick={() => {
              setConfirm('')
              if (confirm === 'kick') onKick()
              else onTransfer()
            }}
          >
            {confirm === 'kick' ? 'Tirar' : 'Passar a sala'}
          </Button>
          <Button variant="ghost" onClick={() => setConfirm('')}>
            Cancelar
          </Button>
        </span>
      )}
    </li>
  )
}

function IconAction({
  label,
  title,
  onClick,
  children,
}: {
  label: string
  title: string
  onClick: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={title}
      onClick={onClick}
      className="flex size-7 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground [&_svg]:size-[15px]"
    >
      {children}
    </button>
  )
}

function Manage({ room, run, onDeleted }: { room: Room; run: Run; onDeleted: () => void }) {
  const [name, setName] = useState(room.name)
  const [max, setMax] = useState(room.max_members)
  const [deleting, setDeleting] = useState(false)
  const changed = name.trim() !== room.name || max !== room.max_members

  return (
    <Card className="flex flex-col gap-4 p-4">
      <div className="grid grid-cols-[1fr_auto] items-start gap-4">
        <Field label="Nome da sala">
          <Input value={name} maxLength={40} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Limits value={max} min={room.members.length} onChange={setMax} />
      </div>
      <div className="flex items-center gap-2">
        <Button disabled={!changed || !name.trim()} onClick={() => run(() => api.updateRoom(room.id, name.trim(), max))}>
          Salvar
        </Button>
        <Button variant="outline" onClick={() => run(() => api.rotateCode(room.id))}>
          <RefreshCw />
          Trocar o código
        </Button>
        <div className="flex-1" />
        {deleting ? (
          <>
            <span className="text-[13px] text-muted-foreground">Apagar a sala para todos?</span>
            <Button variant="destructive" onClick={() => run(() => api.deleteRoom(room.id), onDeleted)}>
              Apagar
            </Button>
            <Button variant="ghost" onClick={() => setDeleting(false)}>
              Cancelar
            </Button>
          </>
        ) : (
          <Button variant="destructive" onClick={() => setDeleting(true)}>
            <Trash2 />
            Apagar sala
          </Button>
        )}
      </div>
    </Card>
  )
}
