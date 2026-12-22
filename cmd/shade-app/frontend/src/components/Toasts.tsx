import { Check, Info } from 'lucide-react'
import { useSyncExternalStore } from 'react'
import { onToast, shownToast } from './toast'

/** Where toast() shows its text. Mounted once, beside the app, so a screen reader follows the region. */
export function Toasts() {
  const current = useSyncExternalStore(onToast, shownToast)
  return (
    <div aria-live="polite" className="pointer-events-none fixed inset-x-0 bottom-4 z-60 flex justify-center [body:has([data-drawer])_&]:right-(--drawer)">
      {current && (
        <div
          key={current.id}
          className="flex h-10 animate-toast items-center gap-2.5 rounded-xl border border-line-toast bg-popover pr-3.5 pl-3 text-[13px] whitespace-nowrap shadow-toast"
        >
          {current.kind === 'done' ? (
            <span aria-hidden className="flex size-[18px] items-center justify-center rounded-full bg-success/15 text-success">
              <Check className="size-[11px]" strokeWidth={3} />
            </span>
          ) : (
            <Info aria-hidden className="size-4 text-muted-foreground" />
          )}
          {current.text}
        </div>
      )}
    </div>
  )
}
