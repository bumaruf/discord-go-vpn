import { RotateCw, X } from 'lucide-react'
import QRCode from 'qrcode'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, errorText } from '../api'
import { loginLink, loginQRCountdown, loginQRExpiry, needsNewLoginQR } from '../login'
import { Button, Card, ErrorText } from './ui'
import { useNow } from './useNow'

type Shown = { code: string; askedAt: number; expiry: number }

/** The login QR the phone reads to sign into this account, asked again each time it expires. */
export function LoginQRDialog({ server, onClose }: { server: string; onClose: () => void }) {
  const now = useNow()
  const [qr, setQR] = useState<Shown | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  // Only the latest ask may show its answer, so a slow one never replaces a newer QR.
  const latest = useRef(0)

  const ask = useCallback(async () => {
    const id = ++latest.current
    const askedAt = Date.now()
    setBusy(true)
    setError('')
    try {
      const { code, expires_at } = await api.createLoginQR()
      if (id === latest.current) setQR({ code, askedAt, expiry: loginQRExpiry(expires_at, askedAt) })
    } catch (err) {
      if (id !== latest.current) return
      setQR(null)
      setError(errorText(err))
    } finally {
      if (id === latest.current) setBusy(false)
    }
  }, [])

  useEffect(() => {
    ask()
    return () => {
      latest.current++
    }
  }, [ask])

  useEffect(() => {
    if (qr && !busy && needsNewLoginQR(qr.expiry, qr.askedAt, now)) ask()
  }, [qr, busy, now, ask])

  useEffect(() => {
    const close = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', close)
    return () => window.removeEventListener('keydown', close)
  }, [onClose])

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70" onClick={onClose}>
      <div
        role="dialog"
        aria-modal
        aria-labelledby="phone-login-title"
        className="w-[340px]"
        onClick={(e) => e.stopPropagation()}
      >
        <Card className="flex flex-col gap-4 p-5">
          <div className="flex items-start justify-between gap-3">
            <div className="flex flex-col gap-1">
              <h2 id="phone-login-title" className="text-base leading-5 font-medium">
                Entrar no celular
              </h2>
              <p className="text-muted-foreground">
                No app Shade do Android, toque em <span className="text-foreground">Ler QR do PC</span> e aponte a
                câmera para o código.
              </p>
            </div>
            <Button variant="ghost" aria-label="Fechar" autoFocus onClick={onClose} className="px-1.5">
              <X />
            </Button>
          </div>

          <div className="flex flex-col items-center gap-3">
            {qr ? (
              <QRSquare text={loginLink(server, qr.code)} />
            ) : (
              <div className="flex size-[205px] items-center justify-center rounded-lg border border-border text-muted-foreground">
                {busy ? 'Gerando o QR…' : 'Sem QR'}
              </div>
            )}
            {qr && <span className="text-muted-foreground tabular-nums">{loginQRCountdown(qr.expiry, now)}</span>}
          </div>

          <ErrorText>{error}</ErrorText>
          {error && !busy && (
            <Button variant="outline" onClick={ask}>
              <RotateCw />
              Tentar de novo
            </Button>
          )}
          <p className="text-xs text-muted-foreground">
            Vale uma vez só. Não mostre a ninguém: ele entra na sua conta.
          </p>
        </Card>
      </div>
    </div>
  )
}

const quietZone = 4
const modulePx = 5

// Dark modules on white with the standard's quiet zone, each module a whole number of pixels
// so no seams show between them: what phone cameras read best.
function QRSquare({ text }: { text: string }) {
  const { side, path } = useMemo(() => {
    const { modules } = QRCode.create(text, { errorCorrectionLevel: 'M' })
    let path = ''
    for (let y = 0; y < modules.size; y++) {
      for (let x = 0; x < modules.size; x++) {
        if (!modules.get(y, x)) continue
        const start = x
        while (x + 1 < modules.size && modules.get(y, x + 1)) x++
        path += `M${start} ${y}h${x - start + 1}v1h-${x - start + 1}z`
      }
    }
    return { side: modules.size + 2 * quietZone, path }
  }, [text])

  return (
    <svg
      role="img"
      aria-label="QR de entrada"
      viewBox={`-${quietZone} -${quietZone} ${side} ${side}`}
      width={side * modulePx}
      height={side * modulePx}
      shapeRendering="crispEdges"
      className="rounded-lg bg-white"
    >
      <path d={path} fill="#000" />
    </svg>
  )
}
