import { Network, RotateCw } from 'lucide-react'
import { useState } from 'react'
import { api, errorText, type State } from '../api'
import { Alert, Button, Dot, ErrorText } from './ui'

const tone = {
  no_service: 'destructive',
  off: 'destructive',
  connecting: 'warning',
  retrying: 'warning',
  unavailable: 'muted',
} as const

/** Says when the room network isn't up, which is the exception: it comes up with the login. */
export function NetworkBanner({ state }: { state: State }) {
  const [error, setError] = useState('')
  const n = state.network
  if (n.state === 'connected') return null

  const stopped = n.state === 'no_service' && state.service_stopped
  const text = {
    no_service: stopped
      ? 'O serviço do Shade está parado neste PC. Reinicie para terminar a atualização.'
      : 'O serviço do Shade não está rodando neste PC. Reinstale o app para as salas funcionarem.',
    off: 'A rede das salas está desligada neste PC.',
    connecting: 'Conectando a rede das salas…',
    retrying: `A rede das salas caiu${n.error ? ` (${n.error})` : ''}; tentando de novo.`,
    unavailable: 'As salas ainda não estão ligadas neste servidor. O túnel do Discord funciona normalmente.',
  }[n.state]

  return (
    <Alert
      tone={n.state === 'no_service' || n.state === 'off' ? 'destructive' : 'default'}
      icon={<Dot tone={tone[n.state]} live={n.state === 'connecting' || n.state === 'retrying'} />}
      action={
        <>
          {n.state === 'off' && (
            <Button
              variant="outline"
              onClick={() => {
                setError('')
                api.networkUp().catch((err: unknown) => setError(errorText(err)))
              }}
            >
              <Network />
              Ligar
            </Button>
          )}
          {stopped && (
            <Button
              variant="outline"
              onClick={() => {
                setError('')
                api.restartService().catch((err: unknown) => setError(errorText(err)))
              }}
            >
              <RotateCw />
              Reiniciar serviço
            </Button>
          )}
        </>
      }
    >
      {text}
      <ErrorText>{error}</ErrorText>
    </Alert>
  )
}
