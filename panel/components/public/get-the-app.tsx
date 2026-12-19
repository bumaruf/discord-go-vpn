import type { ReactNode } from 'react'
import { RELEASES_URL } from '@/lib/downloads'
import { DownloadButton } from './download-button'

/** The download at the foot of a public page's card, with a note on what to do after installing. */
export function GetTheApp({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full flex-col gap-2 border-t pt-5">
      <p className="text-sm text-muted-foreground">Ainda não tem o app?</p>
      <DownloadButton variant="outline" className="w-full" />
      <p className="text-xs text-muted-foreground">{children}</p>
      <a
        href={RELEASES_URL}
        target="_blank"
        rel="noreferrer"
        className="text-xs text-muted-foreground underline underline-offset-4"
      >
        Outros sistemas e versões
      </a>
    </div>
  )
}
