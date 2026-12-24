import { LogOut, Smartphone } from 'lucide-react'
import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { api, errorReason, type Room, type State, type UpdateChannel } from '../api'
import { Avatar } from '../components/Avatar'
import { Button } from '../components/Button'
import { cn } from '../components/cn'
import { LoginQRDialog } from '../components/LoginQRDialog'
import { NicknameField } from '../components/NicknameField'
import { Segmented } from '../components/Segmented'
import { Switch } from '../components/Switch'
import { CutText } from '../components/Tip'

export function Settings({ state, rooms }: { state: State; rooms: Room[] | null }) {
  const { nickname, email } = state.account
  const [phoneLogin, setPhoneLogin] = useState(false)

  return (
    <div className="flex flex-col gap-[18px] pt-1.5">
      <div className="flex flex-col gap-0.5">
        <h1 className="text-[22px] leading-7 font-semibold tracking-[-0.025em]">Configurações</h1>
        <p className="text-[13px] leading-[18px] text-muted-foreground">
          O Discord e as salas ligam pelo Início, e cada interruptor lembra como você deixou.
        </p>
      </div>

      <div className="grid grid-cols-2 items-start gap-4">
        <div className="flex min-w-0 flex-col gap-4">
          <Group title="Conta">
            <div className="flex items-center gap-3 py-3 pr-3 pl-3.5">
              <Avatar self nickname={nickname} className="size-9 text-sm" />
              <span className="flex min-w-0 flex-1 flex-col">
                {nickname && <CutText className="font-medium">{nickname}</CutText>}
                <CutText className="selectable text-xs text-faint">{email}</CutText>
              </span>
              <Button variant="danger" size="sm" onClick={() => api.logout()}>
                <LogOut />
                Sair da conta
              </Button>
            </div>
            <NicknameField state={state} rooms={rooms} />
          </Group>

          <Group title="Celular">
            <div className="flex items-center gap-3 py-3 pr-3 pl-3.5">
              <Text label="App Android" hint="Lê um QR e entra nesta conta, sem e-mail." />
              <Button variant="outline" size="sm" onClick={() => setPhoneLogin(true)}>
                <Smartphone />
                Entrar no celular
              </Button>
            </div>
          </Group>
        </div>

        <Group title="Este PC">
          <AutostartRow />
          <Row label="Servidor" hint="O da sua conta">
            <Value>{state.server_host}</Value>
          </Row>
          <Row label="Versão" hint={isDev(state) ? 'Feita à mão: não se atualiza sozinha' : 'Atualiza sozinho, com assinatura conferida'}>
            <Value>{state.version}</Value>
          </Row>
          {!isDev(state) && <ChannelRow state={state} />}
          {state.error_reports && <ErrorReportsRow on={state.error_reports !== 'off'} />}
        </Group>
      </div>

      {phoneLogin && <LoginQRDialog server={state.server} onClose={() => setPhoneLogin(false)} />}
    </div>
  )
}

/** A build made by hand, which never updates (internal/update). */
const isDev = (state: State) => state.version === 'dev'

const channels: { value: UpdateChannel; label: string }[] = [
  { value: 'stable', label: 'Estável' },
  { value: 'beta', label: 'Beta' },
]

function ChannelRow({ state }: { state: State }) {
  const label = useId()
  const channel = state.update_channel
  const [busy, setBusy] = useState(false)
  const [refused, setRefused] = useState('')
  const gone = state.network.state === 'no_service'

  async function change(next: UpdateChannel) {
    if (busy || next === channel) return
    setBusy(true)
    setRefused('')
    try {
      await api.setUpdateChannel(next)
    } catch (err) {
      setRefused(errorReason(err))
    }
    setBusy(false)
  }

  const error = gone
    ? 'O serviço do Shade não está respondendo. Só dá para trocar com ele funcionando.'
    : refused && `Não deu para mudar: ${refused}`

  return (
    <div className="flex flex-col gap-1.5 px-3.5 py-2.5">
      <div className="flex items-center gap-3">
        <span id={label} className="flex-1 font-medium">
          Atualizações
        </span>
        <Segmented
          labelledBy={label}
          options={channels.map((c) => ({ ...c, disabled: channel === '' }))}
          value={channel}
          onChange={(c) => c && change(c)}
        />
      </div>
      <p role={error ? 'alert' : undefined} className={cn('text-xs wrap-anywhere', error ? 'text-danger' : 'text-faint')}>
        {error || channelHint(channel, state.version)}
      </p>
    </div>
  )
}

function channelHint(channel: State['update_channel'], version: string) {
  if (channel === 'beta')
    return 'As novidades chegam antes e podem ter falhas; ao sair, você fica na versão que tem até a próxima estável.'
  // A version with a suffix isn't stable: someone who left Beta.
  if (channel === 'stable' && version.includes('-')) return 'Você fica nesta versão de teste até sair uma estável mais nova.'
  return 'Você recebe só as versões prontas. No Beta, as novidades chegam antes e podem ter falhas; ao sair, você fica na versão que tem até a próxima estável.'
}

function ErrorReportsRow({ on }: { on: boolean }) {
  const label = useId()
  const [busy, setBusy] = useState(false)
  const [refused, setRefused] = useState('')

  async function change(next: boolean) {
    if (busy) return
    setBusy(true)
    setRefused('')
    try {
      await api.setErrorReports(next)
    } catch (err) {
      setRefused(errorReason(err))
    }
    setBusy(false)
  }

  return (
    <Row
      id={label}
      label="Enviar relatórios de erro"
      hint={refused ? `Não deu para mudar: ${refused}` : 'Os dados técnicos da falha e o número da sua conta. Vale para este PC inteiro.'}
      failed={refused !== ''}
    >
      <span className="-mr-1.5">
        <Switch labelledBy={label} state={on ? 'on' : 'off'} onChange={change} />
      </span>
    </Row>
  )
}

function AutostartRow() {
  const label = useId()
  // Null until the system answers.
  const [on, setOn] = useState<boolean | null>(null)
  const [refused, setRefused] = useState<{ on: boolean; why: string } | null>(null)
  // Only the latest answer counts.
  const latest = useRef(0)
  const changing = useRef(false)

  async function read() {
    const id = ++latest.current
    const now = await api.autostart()
    if (id === latest.current) setOn(now)
  }

  useEffect(() => {
    read()
    // The system's own settings change it too.
    window.addEventListener('focus', read)
    return () => window.removeEventListener('focus', read)
  }, [])

  async function change(next: boolean) {
    if (changing.current) return
    changing.current = true
    setRefused(null)
    try {
      await api.setAutostart(next)
    } catch (err) {
      setRefused({ on: next, why: errorReason(err) })
    }
    await read()
    changing.current = false
  }

  // Done since in the system's own settings, it is no longer an error.
  const error = refused && refused.on !== on ? refused.why : ''

  return (
    <Row
      id={label}
      label="Iniciar com o sistema"
      hint={error ? `Não deu para mudar: ${error}` : 'Abre na bandeja ao entrar no PC'}
      failed={error !== ''}
    >
      {on !== null && (
        <span className="-mr-1.5">
          <Switch labelledBy={label} state={on ? 'on' : error ? 'error' : 'off'} onChange={change} />
        </span>
      )}
    </Row>
  )
}

function Group({ title, children }: { title: string; children: ReactNode }) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="flex min-w-0 flex-col gap-1.5">
      <h2 id={id} className="pl-1 text-[13px] leading-5 font-medium text-muted-foreground">
        {title}
      </h2>
      <div className="flex flex-col divide-y divide-line-faint rounded-[14px] border border-line bg-card shadow-raised">
        {children}
      </div>
    </section>
  )
}

function Row({ children, ...text }: Parameters<typeof Text>[0] & { children: ReactNode }) {
  return (
    <div className="flex min-h-15 items-center gap-3 px-3.5 py-2">
      <Text {...text} />
      {children}
    </div>
  )
}

function Text({ id, label, hint, failed }: { id?: string; label: string; hint: string; failed?: boolean }) {
  return (
    <span className="flex min-w-0 flex-1 flex-col">
      <span id={id} className="font-medium">
        {label}
      </span>
      <span role={failed ? 'alert' : undefined} className={cn('text-xs wrap-anywhere', failed ? 'text-danger' : 'text-faint')}>
        {hint}
      </span>
    </span>
  )
}

function Value({ children }: { children?: string }) {
  return <CutText className="selectable max-w-[60%] font-mono text-xs text-muted-foreground">{children}</CutText>
}
