import { ArrowLeft, Check, Copy, Crown, Link2, LogOut, RefreshCw, Settings2, Trash2, UserMinus } from 'lucide-react'
import { useState } from 'react'
import { api, errorText, type Member, type Room, type State } from '../api'
import type { Screen } from '../App'
import { NetworkBanner } from '../components/NetworkBanner'
import { Avatar, Button, Card, cn, Dot, ErrorText, Field, Input } from '../components/ui'
import { showCode } from '../format'

const limits = [2, 5, 8, 16, 32]
/** Creating with 0 leaves the limit to the server's default, set in the panel. */
export const serverDefaultLimit = 0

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
  const [copied, setCopied] = useState('')

  if (!room) {
    return (
      <div className="flex flex-col items-start gap-4">
        <Button variant="ghost" onClick={() => go({ name: 'rooms' })}>
          <ArrowLeft />
          Salas
        </Button>
        {loaded && <span className="text-muted-foreground">Você não está mais nesta sala.</span>}
      </div>
    )
  }

  const me = state.account.id
  const owner = room.owner_id === me
  const mine = room.members.find((m) => m.account_id === me)
  const online = room.members.filter((m) => m.online).length
  const direct = new Set(state.network.direct ?? [])
  const id = room.id
  const link = state.pages ? `${state.pages}/s/${encodeURIComponent(room.code)}` : ''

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

  async function copy(what: string, text: string) {
    if (await api.copyText(text)) {
      setCopied(what)
      setTimeout(() => setCopied(''), 1800)
    }
  }

  const invite = link
    ? `Entra na minha sala "${room.name}" no Shade: ${link}`
    : `Entra na minha sala "${room.name}" no Shade com o código ${showCode(room.code)}`

  // Owners delete the room; leaving is for everyone else, or an owner alone in it.
  const canLeave = !owner || room.members.length === 1

  return (
    <div className="flex flex-col gap-5">
      <div className="flex items-start justify-between gap-4">
        <div className="flex flex-col gap-1">
          <button
            type="button"
            onClick={() => go({ name: 'rooms' })}
            className="mb-1 inline-flex items-center gap-1 self-start text-[13px] text-muted-foreground hover:text-foreground"
          >
            <ArrowLeft className="size-3.5" />
            Salas
          </button>
          <h1 className="text-[28px] font-semibold leading-[34px] tracking-tight">{room.name}</h1>
          <span className="font-mono text-[13px] text-muted-foreground">
            {room.subnet} · {owner ? 'você é o dono' : `dono: ${room.members.find((m) => m.owner)?.nickname ?? '—'}`} · até{' '}
            {room.max_members} pessoas
          </span>
        </div>
        <div className="flex gap-2">
          {owner && (
            <Button variant="outline" onClick={() => setManaging(!managing)}>
              <Settings2 />
              Gerenciar
            </Button>
          )}
          {canLeave && (
            <Button variant="destructive" onClick={() => run(() => api.leaveRoom(id), () => go({ name: 'rooms' }))}>
              <LogOut />
              Sair da sala
            </Button>
          )}
          <Button onClick={() => copy('invite', invite)}>
            {copied === 'invite' ? <Check /> : <Link2 />}
            {copied === 'invite' ? 'Convite copiado' : 'Convidar'}
          </Button>
        </div>
      </div>

      <ErrorText>{error}</ErrorText>
      <NetworkBanner state={state} />
      {managing && owner && <Manage room={room} run={run} onDeleted={() => go({ name: 'rooms' })} />}

      <div className="grid grid-cols-[1fr_300px] gap-5">
        <Card className="overflow-hidden">
          <div className="flex items-center justify-between border-b border-border px-5 py-3.5">
            <span className="font-medium">
              Membros · {online} de {room.max_members} online
            </span>
            <span className="flex items-center gap-4 text-xs text-muted-foreground">
              <span className="flex items-center gap-1.5">
                <Dot tone="success" /> direto, PC a PC
              </span>
              <span className="flex items-center gap-1.5">
                <Dot tone="warning" /> via servidor
              </span>
            </span>
          </div>
          <div className="grid grid-cols-[1fr_130px_130px_180px] gap-x-4 px-5 py-2 text-xs text-muted-foreground">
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
                direct={direct.has(m.account_id)}
                ownerView={owner}
                onKick={() => run(() => api.kickMember(id, m.account_id))}
                onTransfer={() => run(() => api.transferRoom(id, m.account_id))}
              />
            ))}
          </ul>
        </Card>

        <div className="flex flex-col gap-4">
          <Card className="flex flex-col gap-2 p-5">
            <span className="text-[13px] text-muted-foreground">Seu IP nesta sala</span>
            <button
              type="button"
              onClick={() => mine && copy('ip', mine.address)}
              className="flex items-center gap-2 self-start font-mono text-2xl font-medium"
            >
              {mine?.address ?? '—'}
              {copied === 'ip' ? <Check className="size-4 text-success" /> : <Copy className="size-4 text-muted-foreground" />}
            </button>
            <span className="text-[13px] text-muted-foreground">
              É este endereço que os outros usam para entrar no seu jogo.
              {state.host_name && ` Também vale ${state.host_name}.`}
            </span>
          </Card>
          <Card className="flex flex-col gap-3 p-5">
            <span className="text-[13px] text-muted-foreground">Código da sala</span>
            <span className="selectable font-mono text-3xl font-semibold tracking-widest">{showCode(room.code)}</span>
            <Button variant="outline" onClick={() => copy('link', link || showCode(room.code))}>
              {copied === 'link' ? <Check /> : <Link2 />}
              {link ? 'Copiar link' : 'Copiar código'}
            </Button>
          </Card>
        </div>
      </div>
    </div>
  )
}

function MemberRow({
  member,
  me,
  direct,
  ownerView,
  onKick,
  onTransfer,
}: {
  member: Member
  me: boolean
  direct: boolean
  ownerView: boolean
  onKick: () => void
  onTransfer: () => void
}) {
  const [confirm, setConfirm] = useState<'' | 'kick' | 'transfer'>('')
  let conn = <span className="text-muted-foreground">offline</span>
  if (me) conn = <span className="text-muted-foreground">—</span>
  else if (member.online)
    conn = (
      <span className={cn('flex items-center gap-1.5', direct ? 'text-success' : 'text-warning')}>
        <Dot tone={direct ? 'success' : 'warning'} />
        {direct ? 'direto' : 'via servidor'}
      </span>
    )

  return (
    <li className="grid grid-cols-[1fr_130px_130px_180px] items-center gap-x-4 border-t border-border px-5 py-3">
      <span className="flex items-center gap-2.5">
        <Avatar name={member.nickname} dim={!member.online} />
        <span className={member.online ? '' : 'text-muted-foreground'}>{member.nickname}</span>
        {(me || member.owner) && (
          <span className="text-xs text-muted-foreground">
            {[me && 'você', member.owner && 'dono'].filter(Boolean).join(' · ')}
          </span>
        )}
      </span>
      <span className="selectable font-mono text-[13px]">{member.address}</span>
      <span className="text-[13px]">{conn}</span>
      <span className="flex justify-end gap-1">
        {ownerView && !me && confirm === '' && (
          <>
            <Button variant="ghost" className="h-8 px-2" title="Passar a sala" onClick={() => setConfirm('transfer')}>
              <Crown />
            </Button>
            <Button variant="ghost" className="h-8 px-2" title="Tirar da sala" onClick={() => setConfirm('kick')}>
              <UserMinus />
            </Button>
          </>
        )}
        {confirm !== '' && (
          <>
            <Button
              variant={confirm === 'kick' ? 'destructive' : 'default'}
              className="h-8"
              onClick={() => {
                setConfirm('')
                if (confirm === 'kick') onKick()
                else onTransfer()
              }}
            >
              {confirm === 'kick' ? 'Tirar' : 'Passar a sala'}
            </Button>
            <Button variant="ghost" className="h-8" onClick={() => setConfirm('')}>
              Cancelar
            </Button>
          </>
        )}
      </span>
    </li>
  )
}

function Manage({
  room,
  run,
  onDeleted,
}: {
  room: Room
  run: (action: () => Promise<unknown>, after?: () => void) => Promise<void>
  onDeleted: () => void
}) {
  const [name, setName] = useState(room.name)
  const [max, setMax] = useState(room.max_members)
  const [deleting, setDeleting] = useState(false)
  const changed = name.trim() !== room.name || max !== room.max_members

  return (
    <Card className="flex flex-col gap-4 p-5">
      <div className="grid grid-cols-[1fr_auto] items-end gap-4">
        <Field label="Nome da sala">
          <Input value={name} maxLength={40} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label="Limite de pessoas">
          <Limits value={max} min={room.members.length} onChange={setMax} />
        </Field>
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

export function Limits({
  value,
  min = 0,
  offerServerDefault = false,
  onChange,
}: {
  value: number
  min?: number
  offerServerDefault?: boolean
  onChange: (n: number) => void
}) {
  return (
    <div className="flex gap-1 rounded-lg border border-input bg-card p-1">
      {(offerServerDefault ? [serverDefaultLimit, ...limits] : limits).map((n) => (
        <button
          key={n}
          type="button"
          disabled={n < min}
          onClick={() => onChange(n)}
          className={cn(
            'h-8 min-w-10 rounded-md px-2 font-mono text-[13px] transition-colors disabled:opacity-30',
            value === n ? 'bg-foreground text-background' : 'text-muted-foreground hover:text-foreground',
          )}
        >
          {n === serverDefaultLimit ? 'Padrão' : n}
        </button>
      ))}
    </div>
  )
}
