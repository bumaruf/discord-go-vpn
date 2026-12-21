import { RefreshCw, Trash2 } from 'lucide-react'
import { useRef, useState, type ReactNode } from 'react'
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
  const [error, setError] = useState<{ of: Action | 'name' | 'limit' | 'code'; text: string } | null>(null)
  const errorOf = (action: NonNullable<typeof error>['of']) => (error?.of === action ? error.text : undefined)

  // The limit just chosen, until the room comes back with it.
  const [chosenLimit, setChosenLimit] = useState<number | null>(null)
  if (chosenLimit === room.max_members) setChosenLimit(null)

  const others = room.members.filter((m) => m.account_id !== room.owner_id)
  const newName = name.trim()

  async function attempt(of: NonNullable<typeof error>['of'], action: () => Promise<void>) {
    setError(null)
    try {
      await action()
    } catch (err) {
      setError({ of, text: errorText(err) })
    }
  }

  const busy = useRef(false)
  /** Like attempt, but a click while another action is on its way does nothing. */
  async function attemptOnce(...args: Parameters<typeof attempt>) {
    if (busy.current) return
    busy.current = true
    await attempt(...args)
    busy.current = false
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
    attemptOnce('name', async () => {
      setName((await api.updateRoom(room.id, newName, unchangedLimit)).name)
      onChanged()
      toast('Nome salvo')
    })

  // In line, or a limit chosen right after another could reach the server before it.
  const limitSaves = useRef(Promise.resolve())
  function saveLimit(limit: number) {
    setChosenLimit(limit)
    limitSaves.current = limitSaves.current.then(() =>
      attempt('limit', async () => {
        try {
          await api.updateRoom(room.id, unchangedName, limit)
        } catch (err) {
          setChosenLimit(null)
          throw err
        }
        onChanged()
        toast(`Limite: até ${limit} pessoas`)
      }),
    )
  }

  const rotateCode = () =>
    attemptOnce('code', async () => {
      await api.rotateCode(room.id)
      onChanged()
      toast('Código trocado. O antigo não funciona mais.')
    })

  const kick = ({ account_id, nickname }: Member) =>
    attemptOnce(`kick:${account_id}`, async () => {
      await api.kickMember(room.id, account_id)
      setQuestion(null)
      onChanged()
      toast(`${nickname} saiu da sala`)
    })

  const transfer = ({ account_id, nickname }: Member) =>
    attemptOnce(`transfer:${account_id}`, async () => {
      await api.transferRoom(room.id, account_id)
      onClose()
      onChanged()
      toast(`${room.name} agora é de ${nickname}`)
    })

  const deleteRoom = () =>
    attemptOnce('delete', async () => {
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
              <Button variant="ghost" size="sm" autoFocus onClick={cancel}>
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
              disabled={!newName || newName === room.name}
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
          <Button variant="outline" size="sm" onClick={rotateCode}>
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

/** Someone in the room; what is about to be done to them is asked in their own row. */
function PersonRow({
  member,
  question,
  error,
  onAsk,
  onCancel,
  onKick,
  onTransfer,
}: {
  member: Member
  question: Question | null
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
          <Button variant="ghost" size="xs" className="text-muted-foreground" autoFocus onClick={onCancel}>
            Cancelar
          </Button>
          {asking === kick ? (
            <Button
              variant="danger-solid"
              size="xs"
              className="px-3"
              // It takes the place of the button that asked: a double click there must not answer.
              onClick={(e) => e.detail < 2 && onKick()}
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
            onClick={() => onAsk(transfer)}
          >
            Passar a sala
          </Button>
          <Button
            variant="danger"
            size="xs"
            aria-label={`Tirar ${nickname} da sala`}
            autoFocus={question?.about === kick}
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
