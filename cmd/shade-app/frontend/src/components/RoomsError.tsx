import { Button } from './Button'
import { Notice } from './Notice'

/** The rooms on screen are old, or missing: the server didn't send the list. */
export function RoomsError({ error, onRetry }: { error: string; onRetry: () => void }) {
  return (
    <Notice
      tone="danger"
      title="Não deu para atualizar as salas"
      action={
        <Button variant="outline" size="sm" onClick={onRetry}>
          Tentar de novo
        </Button>
      }
    >
      {error}
    </Notice>
  )
}
