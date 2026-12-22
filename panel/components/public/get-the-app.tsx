import type { ReactNode } from 'react'
import { LATEST_RELEASE_URL } from '@/lib/downloads'
import { DownloadButton, visitorDownload } from './download-button'

const SMALL_LINK = 'text-xs text-muted-foreground underline underline-offset-4'

/** The download at the foot of a public page's card, with a note on what to do after installing. */
export async function GetTheApp({ children }: { children: ReactNode }) {
  const choice = await visitorDownload()
  return (
    <div className="flex w-full flex-col gap-2 border-t pt-5">
      <p className="text-sm text-muted-foreground">Ainda não tem o app?</p>
      <DownloadButton choice={choice} variant="outline" className="w-full" />
      <p className="text-xs text-muted-foreground">{children}</p>
      {choice.system === 'android' && (
        <p className="text-xs text-muted-foreground">
          No celular, o Shade leva só o Discord pelo túnel. As salas e os arquivos ficam no app do
          PC.
        </p>
      )}
      <div className="flex justify-center gap-4">
        {choice.system === 'windows' && (
          <a href={choice.arm64Url} className={SMALL_LINK}>
            Windows em ARM
          </a>
        )}
        <a href={LATEST_RELEASE_URL} target="_blank" rel="noreferrer" className={SMALL_LINK}>
          Outros sistemas
        </a>
      </div>
    </div>
  )
}
