import type { State } from '../api'
import { Button } from '../components/Button'
import { Centered } from '../components/Centered'
import { EclipseSign } from '../components/Eclipse'
import { useNickname } from '../components/NicknameField'
import { Spinner } from '../components/Spinner'
import { TextField } from '../components/TextField'

/** Asks an account without a nickname for one, before the app; it goes away once the account has it. */
export function FirstNickname({ state, onSkip }: { state: State; onSkip: () => void }) {
  const { saving, save, field } = useNickname(state)
  return (
    <Centered steady className="max-w-[340px] gap-5">
      <EclipseSign />
      <div className="flex flex-col items-center gap-1.5 text-center">
        <h1 className="text-[26px] leading-8 font-semibold tracking-[-0.03em]">Como quer ser chamado?</h1>
        <p className="text-pretty text-muted-foreground">É o nome que os outros veem nas salas e quando você manda arquivos.</p>
      </div>
      <form onSubmit={save} noValidate className="flex w-full flex-col gap-4">
        <TextField {...field} autoFocus hint={field.hint || (!field.error && 'Dá para mudar depois, em Configurações.')} />
        <div className="flex flex-col gap-2">
          <Button type="submit" size="lg" busy={saving}>
            {saving && <Spinner />}
            Continuar
          </Button>
          <Button variant="ghost" onClick={onSkip}>
            Agora não
          </Button>
        </div>
      </form>
    </Centered>
  )
}
