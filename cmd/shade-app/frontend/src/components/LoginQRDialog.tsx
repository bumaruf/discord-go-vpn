import { Clock, Lock, RotateCw, TriangleAlert } from 'lucide-react'
import QRCode from 'qrcode'
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, errorText } from '../api'
import { loginLink, loginQRCountdown, loginQRExpiry, needsNewLoginQR } from '../login'
import { Button } from './Button'
import { cn } from './cn'
import { Modal } from './Modal'
import { Spinner } from './Spinner'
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

  // Its last second already counts as over, as in the countdown.
  const expired = qr !== null && qr.expiry - now < 1000

  return (
    <Modal size="lg" title="Entrar no celular" description="O celular entra na sua conta sem e-mail e sem senha." onClose={onClose}>
      <span role="status" className="sr-only">
        {error ? '' : qr && !expired ? 'QR pronto para ler' : 'Gerando o QR…'}
      </span>
      <div className="grid grid-cols-[auto_minmax(0,1fr)] gap-6">
        {qr ? (
          <div
            key={qr.code}
            className={cn(
              'flex min-h-[232px] min-w-[232px] animate-fade items-center justify-center overflow-hidden rounded-2xl bg-white transition-opacity duration-320 ease-out-soft',
              // Blurred too, or a phone would still read it, only to be refused.
              expired && 'opacity-15 blur-[6px]',
            )}
          >
            <LoginQR text={loginLink(server, qr.code)} />
          </div>
        ) : (
          <div className="flex size-[232px] flex-col items-center justify-center gap-3 rounded-2xl border border-line-segment bg-surface-inset p-5 text-center text-[13px] leading-[18px] text-muted-foreground">
            {error ? (
              <>
                <div role="alert" className="flex min-h-0 animate-enter flex-col items-center gap-3">
                  <TriangleAlert aria-hidden className="size-5 shrink-0 text-danger" />
                  <p className="overflow-y-auto text-pretty wrap-anywhere text-foreground">{error}</p>
                </div>
                <Button variant="outline" size="sm" onClick={ask}>
                  <RotateCw />
                  Tentar de novo
                </Button>
              </>
            ) : (
              <>
                <Spinner />
                <span aria-hidden>Gerando o QR…</span>
              </>
            )}
          </div>
        )}

        <div className="flex min-w-0 flex-col justify-between gap-3">
          <ol className="flex flex-col gap-2 stagger">
            <Step n={1}>Abra o Shade no Android</Step>
            <Step n={2}>
              Toque em <b className="font-semibold">Ler QR do PC</b>
            </Step>
            <Step n={3}>Aponte a câmera para o código</Step>
          </ol>
          <p className="flex gap-2.5 rounded-[10px] border border-line-segment bg-surface-inset px-3 py-2.5 text-xs leading-[17px] text-muted-foreground">
            <Lock aria-hidden className="mt-px size-3.5 shrink-0" />
            Vale uma vez só. Não mostre a ninguém: quem ler o código entra na sua conta.
          </p>
        </div>
      </div>

      <div className="flex items-center justify-between gap-4 border-t border-muted pt-4">
        <span className="flex items-center gap-2 text-xs text-muted-foreground tabular-nums">
          {qr && (
            <>
              {expired ? <Spinner /> : <Clock aria-hidden className="size-3.5" />}
              {loginQRCountdown(qr.expiry, now)}
            </>
          )}
        </span>
        <Button variant="outline" onClick={onClose}>
          Pronto
        </Button>
      </div>
    </Modal>
  )
}

function Step({ n, children }: { n: number; children: ReactNode }) {
  return (
    <li className="flex h-11 items-center gap-3 rounded-[10px] border border-line-segment bg-surface-inset px-3">
      <span
        aria-hidden
        className="flex size-[26px] shrink-0 items-center justify-center rounded-full border border-line-control bg-surface-hover font-mono text-xs text-muted-foreground"
      >
        {n}
      </span>
      <span>{children}</span>
    </li>
  )
}

const quietZone = 4
const modulePx = 4

/**
 * Dark modules on white with the standard's quiet zone, each a whole number of pixels so no seams
 * show between them: what phone cameras read best. The mark hides about 7% of them and level Q
 * recovers 25%; level H would need more modules, too small for the same square.
 */
export function LoginQR({ text }: { text: string }) {
  const { size, path } = useMemo(() => {
    const { modules } = QRCode.create(text, { errorCorrectionLevel: 'Q' })
    let path = ''
    for (let y = 0; y < modules.size; y++) {
      for (let x = 0; x < modules.size; x++) {
        if (!modules.get(y, x)) continue
        const start = x
        while (x + 1 < modules.size && modules.get(y, x + 1)) x++
        path += `M${start} ${y}h${x - start + 1}v1h-${x - start + 1}z`
      }
    }
    return { size: modules.size, path }
  }, [text])

  const side = size + 2 * quietZone
  // Odd, as every QR's size is, so it hides only whole modules.
  const hole = 2 * Math.floor(size / 8) + 1
  const plate = hole - 2

  return (
    <svg
      role="img"
      aria-label="QR de entrada"
      viewBox={`-${quietZone} -${quietZone} ${side} ${side}`}
      width={side * modulePx}
      height={side * modulePx}
      shapeRendering="crispEdges"
    >
      <rect x={-quietZone} y={-quietZone} width={side} height={side} fill="#fff" />
      <path d={path} fill="#000" />
      <g transform={`translate(${size / 2} ${size / 2})`} shapeRendering="geometricPrecision">
        <rect x={-hole / 2} y={-hole / 2} width={hole} height={hole} fill="#fff" />
        <rect x={-plate / 2} y={-plate / 2} width={plate} height={plate} rx={plate / 4} fill="#000" />
        <g transform={`scale(${plate / 40}) translate(-12 -12)`} fill="#ededed">
          <circle cx="12" cy="12" r="8" fill="none" stroke="#ededed" strokeWidth="1.8" />
          <path d="M12 4a8 8 0 0 1 0 16a4.5 8 0 0 0 0-16z" />
        </g>
      </g>
    </svg>
  )
}
