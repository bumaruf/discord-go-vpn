import { Ban, DoorOpen, Monitor, UserRound } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import type { AccountView } from '@/lib/account-view'
import { suspendAccount } from '../actions'
import { useAction } from '@/hooks/use-action'
import { suspensionEffects } from './suspension-effects'

const ICONS = { tunnel: Monitor, room: DoorOpen, session: UserRound }

export function SuspendDialog({
  account,
  onOpenDevice,
  onSuspended,
}: {
  account: AccountView
  onOpenDevice: (deviceId: string) => void
  /** Takes the focus, since the button that opened the dialog has left the page. */
  onSuspended: () => void
}) {
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const { pending, run } = useAction()
  const trigger = useRef<HTMLButtonElement>(null)
  const blockInstead = useRef(false)
  const device = account.devices[0]
  const kept =
    account.rooms.length === 0
      ? 'O histórico fica guardado.'
      : `O histórico e o lugar ${account.rooms.length === 1 ? 'na sala' : 'nas salas'} ficam guardados.`

  function change(next: boolean) {
    setOpen(next)
    // Only the tunnels are live: who is in the rooms was read with the page.
    if (next) router.refresh()
  }

  function suspend() {
    run(async () => {
      const result = await suspendAccount(account.id, true)
      setOpen(false)
      return result
    })
  }

  // The drawer opens only once the dialog is gone, or the two would fight over the focus.
  function handOver(event: Event) {
    if (!trigger.current?.isConnected) {
      event.preventDefault()
      onSuspended()
    } else if (blockInstead.current) {
      event.preventDefault()
      blockInstead.current = false
      trigger.current.focus()
      onOpenDevice(device.id)
    }
  }

  return (
    <Dialog open={open} onOpenChange={change}>
      <DialogTrigger asChild>
        <Button ref={trigger} variant="destructive">
          <Ban aria-hidden />
          Suspender conta
        </Button>
      </DialogTrigger>
      <DialogContent className="gap-0 rounded-2xl p-0 sm:max-w-[520px]" onCloseAutoFocus={handOver}>
        <div className="border-b border-hairline py-4 pr-14 pl-5">
          <DialogTitle className="leading-[22px] font-semibold wrap-anywhere">
            Suspender {account.name}?
          </DialogTitle>
        </div>
        <div className="flex flex-col gap-5 p-5">
          <DialogDescription>
            {account.name} sai de tudo agora e não entra de novo até você reativar a conta.
          </DialogDescription>
          <ul className="flex flex-col gap-2.5">
            {suspensionEffects(account).map(({ kind, text }) => {
              const Icon = ICONS[kind]
              return (
                <li key={kind} className="flex items-start gap-2 text-[13px]/[18px]">
                  <Icon className="mt-px size-4 shrink-0 text-muted-foreground" aria-hidden />
                  <span className="min-w-0 wrap-anywhere">{text}</span>
                </li>
              )
            })}
          </ul>
          <p className="text-[13px] text-muted-foreground">
            {kept}
            {device ? (
              <>
                {' Para parar só um dispositivo, '}
                <button
                  type="button"
                  className="rounded-sm text-foreground underline underline-offset-3 outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  onClick={() => {
                    blockInstead.current = true
                    setOpen(false)
                  }}
                >
                  bloqueie o dispositivo
                </button>
                .
              </>
            ) : null}
          </p>
        </div>
        <div className="flex flex-wrap justify-end gap-2 border-t border-hairline px-5 py-3.5">
          <DialogClose asChild>
            <Button variant="ghost" disabled={pending}>
              Cancelar
            </Button>
          </DialogClose>
          <Button variant="danger" disabled={pending} onClick={suspend}>
            {pending ? 'Suspendendo…' : 'Suspender conta'}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
