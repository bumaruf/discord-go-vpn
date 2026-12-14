import { LogOut } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { api, errorText, type Settings as Prefs, type State } from '../api'
import { Button, Card, ErrorText, Toggle } from '../components/ui'

export function Settings({ state }: { state: State }) {
  const [prefs, setPrefs] = useState<Prefs | null>(null)
  const [autostart, setAutostart] = useState<boolean | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    api.settings().then(setPrefs)
    api.autostart().then(setAutostart)
  }, [])

  async function save(next: Prefs) {
    setError('')
    try {
      await api.saveSettings(next)
      setPrefs(next)
    } catch (err) {
      setError(errorText(err))
    }
  }

  async function toggleAutostart(on: boolean) {
    setError('')
    try {
      await api.setAutostart(on)
      setAutostart(on)
    } catch (err) {
      setError(errorText(err))
    }
  }

  return (
    <div className="flex max-w-[760px] flex-col gap-6">
      <h1 className="text-[28px] font-semibold leading-[34px] tracking-tight">Configurações</h1>
      <ErrorText>{error}</ErrorText>

      <Group title="Conta">
        <Row
          label={`${state.account.nickname} · ${state.account.email}`}
          hint={state.account.role === 'admin' ? 'Administrador' : 'Conectado neste PC'}
        >
          <Button variant="danger" onClick={() => api.logout()}>
            <LogOut />
            Sair
          </Button>
        </Row>
      </Group>

      <Group title="Discord">
        <Row label="Ligar o túnel ao abrir o Go VPN" hint="O Discord reinicia dentro do túnel">
          {prefs && (
            <Toggle
              label="Ligar o túnel ao abrir o Go VPN"
              checked={prefs.auto_discord}
              onChange={(on) => save({ ...prefs, auto_discord: on })}
            />
          )}
        </Row>
      </Group>

      <Group title="Salas">
        <Row label="Rede das salas" hint="Sobe sozinha com a sua conta; desligue para sair de todas as salas neste PC">
          <Toggle
            label="Rede das salas"
            checked={!['off', 'no_service', 'unavailable'].includes(state.network.state)}
            disabled={state.network.state === 'no_service' || state.network.state === 'unavailable'}
            onChange={(on) => (on ? api.networkUp() : api.networkDown()).catch((err: unknown) => setError(errorText(err)))}
          />
        </Row>
      </Group>

      <Group title="Sistema">
        <Row label="Iniciar com o sistema" hint="Abre na bandeja ao fazer login">
          {autostart !== null && (
            <Toggle label="Iniciar com o sistema" checked={autostart} onChange={toggleAutostart} />
          )}
        </Row>
        <Row label="Servidor" hint="Vem do convite">
          <span className="font-mono text-[13px] text-muted-foreground">{state.server.replace(/^https:\/\//, '')}</span>
        </Row>
        <Row label="Versão" hint="Atualização automática assinada">
          <span className="font-mono text-[13px] text-muted-foreground">{state.version}</span>
        </Row>
      </Group>
    </div>
  )
}

function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-xs font-medium tracking-wider text-muted-foreground uppercase">{title}</h2>
      <Card className="divide-y divide-border">{children}</Card>
    </section>
  )
}

function Row({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <div className="flex items-center gap-4 px-5 py-4">
      <div className="flex flex-1 flex-col gap-0.5">
        <span>{label}</span>
        {hint && <span className="text-[13px] text-muted-foreground">{hint}</span>}
      </div>
      {children}
    </div>
  )
}
