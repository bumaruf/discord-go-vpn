import { RotateCw } from 'lucide-react'
import { useState } from 'react'
import { api, errorText, type State } from '../api'
import { Button } from './Button'
import { EmptyState } from './EmptyState'
import { Notice } from './Notice'

/** Says, over a screen that needs the rooms network, why it isn't up and the one way out, once that is settled (useSettled). */
export function NetworkNotice({ state, settled }: { state: State; settled: boolean }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const { state: network, error: reason } = state.network

  async function act(action: () => Promise<void>) {
    setBusy(true)
    setError('')
    try {
      await action()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  switch (network) {
    case 'no_service':
      if (!settled) return null
      if (!state.service_stopped)
        return (
          <Notice tone="danger" title="O serviço do Shade não está respondendo neste PC">
            Reinicie o PC. Se continuar assim, reinstale o Shade.
          </Notice>
        )
      return (
        <Notice
          tone="danger"
          title="O serviço do Shade está parado neste PC"
          action={
            <Button size="sm" disabled={busy} onClick={() => act(api.restartService)}>
              <RotateCw />
              {busy ? 'Reiniciando…' : 'Reiniciar serviço'}
            </Button>
          }
        >
          {error || 'Ele para ao terminar uma atualização. Reinicie para ligar o Discord e as salas.'}
        </Notice>
      )
    case 'off':
      if (!settled) return null
      return (
        <Notice
          tone="warning"
          title="A rede das salas está desligada neste PC"
          action={
            <Button size="sm" disabled={busy} onClick={() => act(api.networkUp)}>
              Ligar
            </Button>
          }
        >
          {error || 'Sem ela, ninguém alcança você nas salas.'}
        </Notice>
      )
    case 'retrying':
      return (
        <Notice tone="warning" title="A rede das salas caiu">
          Tentando de novo…{reason && ` Motivo: ${reason}`}
        </Notice>
      )
    default:
      return null
  }
}

/** Takes the place of a screen that needs the rooms, on a server that has them off. */
export function NoRoomsOnServer() {
  return (
    <EmptyState title="Este servidor está sem salas">
      Quem cuida dele ainda não ligou as salas. O túnel do Discord funciona normalmente.
    </EmptyState>
  )
}
