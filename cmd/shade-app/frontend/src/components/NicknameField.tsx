import { useEffect, useState, type FormEvent } from 'react'
import { api, errorText, type State } from '../api'
import { nicknameError } from '../login'
import { Button } from './Button'
import { TextField } from './TextField'
import { toast } from './toast'

/** This account's nickname, with the address in the rooms that what is typed would give. */
export function NicknameField({ state }: { state: State }) {
  const saved = state.account.nickname
  // Null follows the saved nickname, which another device may change.
  const [draft, setDraft] = useState<string | null>(null)
  const [address, setAddress] = useState(state.host_name ?? '')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const typed = draft ?? saved
  const nickname = typed.trim()

  useEffect(() => setDraft((d) => (d?.trim() === saved ? null : d)), [saved])

  useEffect(() => {
    let current = true
    api.roomName(typed).then((name) => current && setAddress(name))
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
        hint={!error && nickname && <AddressHint address={address} current={state.host_name} />}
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

function AddressHint({ address, current }: { address: string; current?: string }) {
  if (!address) return <>Use pelo menos uma letra de A a Z ou um número, para ter um endereço nas salas.</>
  return (
    <>
      Seu endereço nas salas{address === current ? ': ' : ' vai ser '}
      <span className="selectable font-mono wrap-anywhere text-muted-foreground">{address}</span>
    </>
  )
}
