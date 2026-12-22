import { useState, type FormEvent } from 'react'
import { api, errorText, type Room } from '../api'
import { Button } from './Button'
import { ErrorLine } from './ErrorLine'
import { Modal } from './Modal'
import { toast } from './toast'

/** Asks before leaving a room, which only an invitation undoes. */
export function RoomLeave({ room, onLeft, onClose }: { room: Room; onLeft: () => void; onClose: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function leave(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.leaveRoom(room.id)
      onLeft()
      toast(`Você saiu de ${room.name}`)
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Modal
      title={`Sair de ${room.name}?`}
      description="Para voltar depois, você precisa de um convite."
      onClose={onClose}
      onSubmit={leave}
      actions={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancelar
          </Button>
          <Button type="submit" variant="danger-solid" disabled={busy}>
            Sair da sala
          </Button>
        </>
      }
    >
      <p className="text-[13px] leading-[18px] text-muted-foreground">
        Você deixa de ter um IP nela. Quem está lá vê que você saiu.
      </p>
      <ErrorLine>{error}</ErrorLine>
    </Modal>
  )
}
