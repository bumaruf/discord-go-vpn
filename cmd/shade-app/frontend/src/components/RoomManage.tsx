import { RefreshCw, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { api, errorText, type Member, type Room } from '../api'
import { showCode } from '../format'
import { Drawer } from './Drawer'
import { Limits } from './Limits'
import { toast } from './toast'
import { Button, ErrorText, Field, Input } from './ui'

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
  const [max, setMax] = useState(room.max_members)
  const [deleting, setDeleting] = useState(false)
  const [error, setError] = useState('')
  const changed = name.trim() !== room.name || max !== room.max_members
  const others = room.members.filter((m) => m.account_id !== room.owner_id)

  async function run(action: () => Promise<unknown>, after = onChanged) {
    setError('')
    try {
      await action()
      after()
    } catch (err) {
      setError(errorText(err))
    }
  }

  function deleted() {
    onDeleted()
    toast(`${room.name} foi apagada`)
  }

  return (
    <Drawer
      title={`Gerenciar ${room.name}`}
      onClose={onClose}
      footer={
        deleting ? (
          <div className="flex items-center gap-2">
            <span className="flex-1 text-[13px] text-muted-foreground">Apagar a sala para todos?</span>
            <Button variant="ghost" onClick={() => setDeleting(false)}>
              Cancelar
            </Button>
            <Button variant="destructive" onClick={() => run(() => api.deleteRoom(room.id), deleted)}>
              Apagar
            </Button>
          </div>
        ) : (
          <Button variant="destructive" onClick={() => setDeleting(true)}>
            <Trash2 />
            Apagar sala
          </Button>
        )
      }
    >
      <ErrorText>{error}</ErrorText>
      <Field label="Nome da sala">
        <Input value={name} maxLength={40} onChange={(e) => setName(e.target.value)} />
      </Field>
      <Limits value={max} min={room.members.length} onChange={setMax} />
      <div className="flex items-center gap-2">
        <Button disabled={!changed || !name.trim()} onClick={() => run(() => api.updateRoom(room.id, name.trim(), max))}>
          Salvar
        </Button>
        <Button variant="outline" onClick={() => run(() => api.rotateCode(room.id))}>
          <RefreshCw />
          Trocar o código
        </Button>
        <span className="selectable ml-auto font-mono whitespace-nowrap">{showCode(room.code)}</span>
      </div>
      <ul aria-label="Pessoas" className="flex flex-col">
        {others.map((m) => (
          <PersonRow
            key={m.account_id}
            member={m}
            onKick={() => run(() => api.kickMember(room.id, m.account_id))}
            onTransfer={() => run(() => api.transferRoom(room.id, m.account_id))}
          />
        ))}
      </ul>
    </Drawer>
  )
}

function PersonRow({ member, onKick, onTransfer }: { member: Member; onKick: () => void; onTransfer: () => void }) {
  const [confirm, setConfirm] = useState<'' | 'kick' | 'transfer'>('')
  const { nickname } = member

  return (
    <li className="flex min-h-11 items-center gap-1 border-t border-muted">
      <span className="min-w-0 flex-1 truncate">{nickname}</span>
      {confirm === '' ? (
        <>
          <Button variant="ghost" aria-label={`Passar a sala para ${nickname}`} onClick={() => setConfirm('transfer')}>
            Passar a sala
          </Button>
          <Button variant="ghost" aria-label={`Tirar ${nickname} da sala`} onClick={() => setConfirm('kick')}>
            Tirar
          </Button>
        </>
      ) : (
        <>
          <Button variant="ghost" onClick={() => setConfirm('')}>
            Cancelar
          </Button>
          <Button
            variant={confirm === 'kick' ? 'destructive' : 'default'}
            onClick={() => {
              setConfirm('')
              if (confirm === 'kick') onKick()
              else onTransfer()
            }}
          >
            {confirm === 'kick' ? 'Tirar da sala' : 'Passar a sala'}
          </Button>
        </>
      )}
    </li>
  )
}
