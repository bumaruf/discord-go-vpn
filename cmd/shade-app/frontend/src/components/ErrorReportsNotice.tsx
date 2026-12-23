import { useState } from 'react'
import { api, errorText } from '../api'
import { useAppState } from '../store'
import { Button } from './Button'
import { ErrorLine } from './ErrorLine'
import { Modal } from './Modal'

/** Says once what the error reports are. None leaves this computer before the answer. */
export function ErrorReportsNotice() {
  const state = useAppState()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  if (state?.error_reports !== 'not_told') return null

  async function answer(on: boolean) {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      await api.setErrorReports(on)
    } catch (err) {
      setError(errorText(err))
    }
    setBusy(false)
  }

  return (
    <Modal
      title="Relatórios de erro"
      onClose={() => answer(true)}
      actions={
        <>
          <Button variant="ghost" busy={busy} onClick={() => answer(false)}>
            Desligar
          </Button>
          <Button busy={busy} onClick={() => answer(true)}>
            Entendi
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-2.5 text-[13px] leading-[19px] text-pretty text-muted-foreground">
        <p>
          Quando algo quebra, o Shade avisa quem cuida dele. Vão o tipo da falha e em que ponto do programa ela aconteceu, a versão,
          o sistema e o processador, e o número interno da sua conta.
        </p>
        <p>Seu IP, e-mail, salas, arquivos e conversas não vão.</p>
        <p>
          Dá para desligar agora ou depois, em Configurações. Os detalhes estão em{' '}
          <span className="selectable text-foreground">shade.bumaruf.dev/privacy</span>.
        </p>
      </div>
      {error && <ErrorLine>{error}</ErrorLine>}
    </Modal>
  )
}
