import { useEffect, useState, type FormEvent } from 'react'
import { api, errorText, type Room, type State } from '../api'
import { nicknameError } from '../login'
import { nameTaken } from '../rooms'
import { Button } from './Button'
import { TextField } from './TextField'
import { toast } from './toast'

/** This account's nickname, with the room name that what is typed would give. */
export function NicknameField({ state, rooms }: { state: State; rooms: Room[] | null }) {
  const saved = state.account.nickname
  // Null follows the saved nickname, which another device may change.
  const [draft, setDraft] = useState<string | null>(null)
  const [roomName, setRoomName] = useState(state.host_name ?? '')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const typed = draft ?? saved
  const nickname = typed.trim()
  const takenIn = (rooms ?? []).filter((r) => nameTaken(r, state.account.id)).map((r) => r.name)

  useEffect(() => setDraft((d) => (d?.trim() === saved ? null : d)), [saved])

  useEffect(() => {
    let current = true
    api.roomName(typed).then((name) => current && setRoomName(name))
    return () => {
      current = false
    }
  }, [typed])

  async function save(e: FormEvent) {
    e.preventDefault()
    if (saving) return
    const wrong = nicknameError(nickname)
    setError(wrong)
    if (wrong) return
    setSaving(true)
    try {
      await api.updateNickname(nickname)
      toast('Apelido salvo')
    } catch (err) {
      setError(errorText(err))
    }
    setSaving(false)
  }

  return (
    <form onSubmit={save} className="px-3.5 py-3">
      <TextField
        label="Apelido"
        size="md"
        maxLength={24}
        autoComplete="off"
        spellCheck={false}
        value={typed}
        onChange={(e) => {
          setDraft(e.target.value)
          setError('')
        }}
        error={error || undefined}
        hint={!error && nickname && <RoomNameHint roomName={roomName} current={state.host_name} takenIn={takenIn} />}
        action={
          <Button
            type="submit"
            variant="outline"
            className="text-[13px]"
            busy={saving}
            disabled={!nickname || nickname === saved}
          >
            Salvar
          </Button>
        }
      />
    </form>
  )
}

const names = new Intl.ListFormat('pt-BR')

function RoomNameHint({ roomName, current, takenIn }: { roomName: string; current?: string; takenIn: string[] }) {
  if (!roomName) return <>Use pelo menos uma letra de A a Z ou um número, para ter um endereço nas salas.</>
  return (
    <>
      Seu endereço nas salas{roomName === current ? ': ' : ' vai ser '}
      <span className="selectable font-mono wrap-anywhere text-muted-foreground">{roomName}</span>
      {roomName === current && takenIn.length > 0 && (
        <span className="block text-warning">Em {names.format(takenIn)}, ele é de quem chegou antes.</span>
      )}
    </>
  )
}
