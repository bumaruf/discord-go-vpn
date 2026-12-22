import { useEffect, useRef, useState, type FormEvent } from 'react'
import { api, errorText, type Room, type State } from '../api'
import { nicknameError } from '../login'
import { nameTaken } from '../rooms'
import { Button } from './Button'
import { TextField } from './TextField'
import { toast } from './toast'
import { useRoomName } from './useRoomName'

/** This account's nickname being typed: what its TextField shows, and save, which says whether it saved. */
export function useNickname(state: State, takenIn: string[] = []) {
  const saved = state.account.nickname
  // Null follows the saved nickname, which another device may change.
  const [draft, setDraft] = useState<string | null>(null)
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const typed = draft ?? saved
  const nickname = typed.trim()
  const roomName = useRoomName(typed, state.host_name)

  useEffect(() => setDraft((d) => (d?.trim() === saved ? null : d)), [saved])

  async function save(e: FormEvent): Promise<boolean> {
    e.preventDefault()
    if (saving) return false
    const wrong = nicknameError(nickname)
    setError(wrong)
    if (wrong) return false
    setSaving(true)
    try {
      await api.updateNickname(nickname)
      return true
    } catch (err) {
      setError(errorText(err))
      return false
    } finally {
      setSaving(false)
    }
  }

  const field = {
    label: 'Apelido',
    maxLength: 24,
    autoComplete: 'off',
    spellCheck: false,
    value: typed,
    onChange: (e: { target: { value: string } }) => {
      setDraft(e.target.value)
      setError('')
    },
    error: error || undefined,
    hint: !error && nickname && roomName !== null && <RoomNameHint roomName={roomName} current={state.host_name} takenIn={takenIn} />,
  }
  return { nickname, saving, save, field }
}

/** The nickname in the settings, saved beside it. */
export function NicknameField({ state, rooms }: { state: State; rooms: Room[] | null }) {
  const takenIn = (rooms ?? []).filter((r) => nameTaken(r, state.account.id)).map((r) => r.name)
  const { nickname, saving, save, field } = useNickname(state, takenIn)

  return (
    <form
      onSubmit={async (e) => {
        if (await save(e)) toast('Apelido salvo')
      }}
      className="px-3.5 py-3"
    >
      <TextField
        {...field}
        size="md"
        action={
          <Button
            type="submit"
            variant="outline"
            className="text-[13px]"
            busy={saving}
            disabled={!nickname || nickname === state.account.nickname}
          >
            Salvar
          </Button>
        }
      />
    </form>
  )
}

/**
 * The nickname edited where its room name shows. The field holds the nickname as written, capitals
 * and spaces included, since that is what is saved; the hint has the address it gives.
 */
export function NicknameEditor({ state, takenIn, onClose }: { state: State; takenIn: string[]; onClose: () => void }) {
  const { nickname, saving, save, field } = useNickname(state, takenIn)
  const input = useRef<HTMLInputElement>(null)
  useEffect(() => {
    input.current?.focus()
    input.current?.select()
  }, [])

  return (
    <form
      noValidate
      onSubmit={async (e) => {
        if (nickname && nickname === state.account.nickname) {
          e.preventDefault()
          onClose()
        } else if (await save(e)) {
          toast('Apelido salvo')
          onClose()
        }
      }}
      onKeyDown={(e) => {
        if (e.key !== 'Escape') return
        e.preventDefault()
        if (!saving) onClose()
      }}
    >
      <TextField
        {...field}
        ref={input}
        size="name"
        suffix=".shade"
        label={
          <>
            Seu apelido<span className="text-xs text-faint"> · Muda em todas as salas</span>
          </>
        }
        action={
          <>
            <Button type="submit" className="text-[13px]" busy={saving}>
              Salvar
            </Button>
            <Button variant="outline" className="text-[13px]" busy={saving} onClick={onClose}>
              Cancelar
            </Button>
          </>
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
