import { RefreshCw, Trash2 } from 'lucide-react'
import { useRef, useState, type MouseEvent, type ReactNode } from 'react'
import { api, errorText, type Member, type Room } from '../api'
import { showCode } from '../format'
import { memberStatus } from '../rooms'
import { Button } from './Button'
import { Drawer } from './Drawer'
import { ErrorLine } from './ErrorLine'
import { Limits } from './Limits'
import { TextField } from './TextField'
import { toast } from './toast'

/** An action that asks first: deleting the room, or something done to one person. */
type Action = 'delete' | `kick:${string}` | `transfer:${string}`
/** What talks to the server, and so can fail. */
type Save = Action | 'name' | 'limit' | 'code'
/** What the drawer is asking; cancelled, it remembers which button to give the focus back to. */
type Question = { about: Action; open: boolean }

const unchangedName = ''
const unchangedLimit = 0

/** What the owner changes in a room: its name, limit and code, who is in it, and deleting it. */
export function RoomManage({
  room,
  onChanged,
  onDeleted,
  onClose,
}: {
  room: Room
  onChanged: () => void
  onDeleted: () => void
  onClose: () => void
}) {
  const [name, setName] = useState(room.name)
  const [question, setQuestion] = useState<Question | null>(null)
  const [error, setError] = useState<{ of: Save; text: string } | null>(null)
  const errorOf = (save: Save) => (error?.of === save ? error.text : undefined)
  // While one is on its way the rest is disabled, but not its own button, which would lose the focus.
  const [pending, setPending] = useState<Save | null>(null)
  const waits = (save: Save) => pending !== null && pending !== save

  // The limit just chosen, until the room comes back with it.
  const [chosenLimit, setChosenLimit] = useState<number | null>(null)
  if (chosenLimit === room.max_members) setChosenLimit(null)

  const others = room.members.filter((m) => m.account_id !== room.owner_id)
  const newName = name.trim()

  // One at a time, or the server, which writes the whole room, could undo one save with another.
  const queue = useRef(Promise.resolve())
  function enqueue(of: Save, save: () => Promise<void>): Promise<void> {
    queue.current = queue.current.then(async () => {
      setError(null)
      try {
        await save()
      } catch (err) {
        setError({ of, text: errorText(err) })
      }
    })
    return queue.current
  }

  async function run(of: Save, save: () => Promise<void>) {
    if (pending) return
    setPending(of)
    await enqueue(of, save)
    setPending(null)
  }

  function ask(about: Action) {
    setError(null)
    setQuestion({ about, open: true })
  }

  function cancel() {
    setError(null)
    setQuestion((q) => q && { ...q, open: false })
  }

  const saveName = () =>
    run('name', async () => {
      const saved = await api.updateRoom(room.id, newName, unchangedLimit)
      setName((typed) => (typed === name ? saved.name : typed))
      onChanged()
      toast('Nome salvo')
    })

  /** Unlike the others, it can be chosen again while it saves: the arrows go through the limits. */
  function saveLimit(limit: number) {
    if (pending) return
    setChosenLimit(limit)
    enqueue('limit', async () => {
      try {
        await api.updateRoom(room.id, unchangedName, limit)
      } catch (err) {
        setChosenLimit(null)
        throw err
      }
      onChanged()
      toast(`Limite: até ${limit} pessoas`)
    })
  }

  const rotateCode = () =>
    run('code', async () => {
      await api.rotateCode(room.id)
      onChanged()
      toast('Código trocado. O antigo não funciona mais.')
    })

  const kick = ({ account_id, nickname }: Member) =>
    run(`kick:${account_id}`, async () => {
      await api.kickMember(room.id, account_id)
      setQuestion(null)
      onChanged()
      toast(`${nickname} saiu da sala`)
    })

  const transfer = ({ account_id, nickname }: Member) =>
    run(`transfer:${account_id}`, async () => {
      await api.transferRoom(room.id, account_id)
      onClose()
      onChanged()
      toast(`${room.name} agora é de ${nickname}`)
    })

  const deleteRoom = () =>
    run('delete', async () => {
      await api.deleteRoom(room.id)
      onDeleted()
      toast(`${room.name} foi apagada`)
    })

  return (
    <Drawer
      title={`Gerenciar ${room.name}`}
      onClose={onClose}
      footer={
        question?.open && question.about === 'delete' ? (
          <div className="flex animate-enter flex-col gap-2.5">
            <p role="alert" className="text-[13px] leading-[18px] text-muted-foreground">
              <b className="font-semibold text-foreground">Apagar {room.name} para todos?</b> Ninguém mais entra nela, e não
              dá para desfazer.
            </p>
            <ErrorLine>{errorOf('delete')}</ErrorLine>
            <div className="flex justify-end gap-2">
              <Button variant="ghost" size="sm" autoFocus disabled={pending !== null} onClick={cancel}>
                Cancelar
              </Button>
              <Button variant="danger-solid" size="sm" onClick={deleteRoom}>
                Apagar sala
              </Button>
            </div>
          </div>
        ) : (
          <Button
            variant="danger-outline"
            className="text-[13px]"
            autoFocus={question?.about === 'delete'}
            disabled={waits('delete')}
            onClick={() => ask('delete')}
          >
            <Trash2 />
            Apagar sala
          </Button>
        )
      }
    >
      <form
        onSubmit={(e) => {
          e.preventDefault()
          saveName()
        }}
      >
        <TextField
          label="Nome"
          size="md"
          maxLength={40}
          autoComplete="off"
          value={name}
          onChange={(e) => setName(e.target.value)}
          error={errorOf('name')}
          action={
            <Button
              type="submit"
              variant="outline"
              className="text-[13px]"
              disabled={waits('name') || !newName || newName === room.name}
            >
              Salvar
            </Button>
          }
        />
      </form>

      <div className="flex flex-col gap-1.5">
        <Limits value={chosenLimit ?? room.max_members} min={room.members.length} onChange={saveLimit} />
        {others.length > 0 && (
          <Hint>Já são {room.members.length} na sala, então o limite não fica abaixo disso.</Hint>
        )}
        <ErrorLine>{errorOf('limit')}</ErrorLine>
      </div>

      <div className="flex flex-col gap-1.5">
        <span className="text-[13px] leading-[18px] text-muted-foreground">Código para convidar</span>
        <div className="flex items-center justify-between gap-2">
          <span aria-live="polite" className="selectable font-mono text-lg leading-6 tracking-[0.12em]">
            {showCode(room.code)}
          </span>
          <Button variant="outline" size="sm" disabled={waits('code')} onClick={rotateCode}>
            <RefreshCw />
            Trocar o código
          </Button>
        </div>
        <Hint>Trocar faz o código e o link antigos pararem de funcionar.</Hint>
        <ErrorLine>{errorOf('code')}</ErrorLine>
      </div>

      <div className="flex flex-col gap-1">
        <h3 className="text-[13px] leading-[18px] text-muted-foreground">Pessoas</h3>
        {others.length === 0 && <Hint>Só você por enquanto.</Hint>}
        <ul className="flex flex-col">
          {others.map((m) => (
            <PersonRow
              key={m.account_id}
              member={m}
              question={question}
              disabled={pending !== null}
              error={errorOf(`kick:${m.account_id}`) ?? errorOf(`transfer:${m.account_id}`)}
              onAsk={ask}
              onCancel={cancel}
              onKick={() => kick(m)}
              onTransfer={() => transfer(m)}
            />
          ))}
        </ul>
      </div>
    </Drawer>
  )
}

function Hint({ children }: { children: ReactNode }) {
  return <p className="text-xs leading-4 text-faint">{children}</p>
}

/** The answers take the place of the buttons that ask, where the second click of a double must not answer. */
const unlessDouble = (answer: () => void) => (e: MouseEvent) => {
  if (e.detail < 2) answer()
}

/** Someone in the room; what is about to be done to them is asked in their own row. */
function PersonRow({
  member,
  question,
  disabled,
  error,
  onAsk,
  onCancel,
  onKick,
  onTransfer,
}: {
  member: Member
  question: Question | null
  /** Something is on its way to the server. */
  disabled: boolean
  error?: string
  onAsk: (about: Action) => void
  onCancel: () => void
  onKick: () => void
  onTransfer: () => void
}) {
  const { account_id, nickname } = member
  const kick: Action = `kick:${account_id}`
  const transfer: Action = `transfer:${account_id}`
  const asking = question?.open ? question.about : null
  // Without this PC's own path to them: only what the server knows.
  const status = memberStatus(member, '', { state: 'off' })

  return (
    <li className="flex min-h-[46px] flex-col justify-center gap-1 border-b border-line-faint py-1">
      {asking === kick || asking === transfer ? (
        <div className="flex items-center gap-2.5">
          <span role="alert" className="min-w-0 flex-1 animate-enter text-[13px] leading-[18px] wrap-anywhere">
            {asking === kick ? `Tirar ${nickname} da sala?` : `Passar a sala para ${nickname}? Você deixa de ser o dono.`}
          </span>
          <Button
            variant="ghost"
            size="xs"
            className="text-muted-foreground"
            autoFocus
            disabled={disabled}
            onClick={unlessDouble(onCancel)}
          >
            Cancelar
          </Button>
          {asking === kick ? (
            <Button
              variant="danger-solid"
              size="xs"
              className="px-3"
              onClick={unlessDouble(onKick)}
            >
              Tirar
            </Button>
          ) : (
            <Button size="xs" className="px-3" onClick={onTransfer}>
              Passar
            </Button>
          )}
        </div>
      ) : (
        <div className="flex items-center gap-2.5">
          <span
            aria-hidden
            className="flex size-7 flex-none items-center justify-center rounded-full border border-line-control bg-surface-hover text-[11px] font-semibold"
          >
            {(nickname.trim()[0] ?? '?').toUpperCase()}
          </span>
          <span className="flex min-w-0 flex-1 flex-col">
            <span title={nickname} className="truncate leading-[18px] font-medium">
              {nickname}
            </span>
            <span className="text-xs leading-4 text-faint">{status.text}</span>
          </span>
          <Button
            variant="ghost"
            size="xs"
            aria-label={`Passar a sala para ${nickname}`}
            autoFocus={question?.about === transfer}
            disabled={disabled}
            onClick={() => onAsk(transfer)}
          >
            Passar a sala
          </Button>
          <Button
            variant="danger"
            size="xs"
            aria-label={`Tirar ${nickname} da sala`}
            autoFocus={question?.about === kick}
            disabled={disabled}
            onClick={() => onAsk(kick)}
          >
            Tirar
          </Button>
        </div>
      )}
      <ErrorLine>{error}</ErrorLine>
    </li>
  )
}
