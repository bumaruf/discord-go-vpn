import { LogOut, QrCode } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { api, errorText, type Settings as Prefs, type State } from '../api'
import { PageHeader } from '../components/PageHeader'
import { PhoneLogin } from '../components/PhoneLogin'
import { Button, Card, ErrorText, Toggle } from '../components/ui'

export function Settings({ state }: { state: State }) {
  const [prefs, setPrefs] = useState<Prefs | null>(null)
  const [autostart, setAutostart] = useState<boolean | null>(null)
  const [error, setError] = useState('')
  const [phoneLogin, setPhoneLogin] = useState(false)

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
    <>
      <PageHeader title="Configurações" />
      <ErrorText>{error}</ErrorText>

      <div className="grid grid-cols-2 items-start gap-4">
        <div className="flex min-w-0 flex-col gap-4">
          <Group title="Conta">
            <Row
              label={`${state.account.nickname} · ${state.account.email}`}
              hint={state.account.role === 'admin' ? 'Administrador' : 'Conectado neste PC'}
            >
              <Button variant="destructive" onClick={() => api.logout()}>
                <LogOut />
                Sair da conta
              </Button>
            </Row>
          </Group>

          <Group title="Discord">
            <Row label="Ligar o túnel ao abrir o Shade" hint="O Discord reinicia dentro do túnel">
              {prefs && (
                <Toggle
                  label="Ligar o túnel ao abrir o Shade"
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
                disabled={state.network.state === 'no_service'}
                onChange={(on) => (on ? api.networkUp() : api.networkDown()).catch((err: unknown) => setError(errorText(err)))}
              />
            </Row>
          </Group>
        </div>

        <div className="flex min-w-0 flex-col gap-4">
          <Group title="Sistema">
            <Row label="Iniciar com o sistema" hint="Abre na bandeja ao fazer login">
              {autostart !== null && (
                <Toggle label="Iniciar com o sistema" checked={autostart} onChange={toggleAutostart} />
              )}
            </Row>
            <Row label="Servidor" hint="Vem do convite">
              <span className="font-mono text-xs text-muted-foreground">{state.server_host}</span>
            </Row>
            <Row label="Versão" hint="Atualização automática assinada">
              <span className="font-mono text-xs text-muted-foreground">{state.version}</span>
            </Row>
          </Group>

          <Group title="Celular">
            <Row label="Entrar no celular" hint="O app Android lê um QR e entra nesta conta, sem e-mail">
              <Button variant="outline" onClick={() => setPhoneLogin(true)}>
                <QrCode />
                Mostrar QR
              </Button>
            </Row>
          </Group>
        </div>
      </div>

      {phoneLogin && <PhoneLogin server={state.server} onClose={() => setPhoneLogin(false)} />}
    </>
  )
}

function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex min-w-0 flex-col gap-2">
      <h2 className="text-xs leading-4 font-medium tracking-[0.06em] text-muted-foreground uppercase">{title}</h2>
      <Card className="divide-y divide-border">{children}</Card>
    </section>
  )
}

function Row({ label, hint, children }: { label: string; hint?: string; children: ReactNode }) {
  return (
    <div className="flex items-center gap-3 px-4 py-3">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="truncate" title={label}>
          {label}
        </span>
        {hint && <span className="text-[13px] leading-[18px] text-muted-foreground">{hint}</span>}
      </div>
      {children}
    </div>
  )
}
