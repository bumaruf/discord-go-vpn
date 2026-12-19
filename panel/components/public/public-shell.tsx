import type { ReactNode } from 'react'
import { BrandMark } from '@/components/ui/brand-mark'
import { DownloadButton, visitorDownload } from './download-button'

/** The frame of the pages anyone with a link opens: invite, room and email authorization. */
export async function PublicShell({ children }: { children: ReactNode }) {
  const choice = await visitorDownload()
  return (
    <div className="flex min-h-screen flex-col">
      <header className="border-b bg-background">
        <div className="mx-auto flex h-14 max-w-6xl items-center gap-3 px-4 sm:px-6">
          <span className="flex items-center gap-2.5 text-sm font-medium">
            <BrandMark />
            Shade
          </span>
          <DownloadButton
            choice={choice}
            variant="outline"
            className="ml-auto"
            label="Baixar o app"
          />
        </div>
      </header>
      <main className="flex flex-1 items-center justify-center px-4 py-12">
        <div className="w-full max-w-[400px]">{children}</div>
      </main>
    </div>
  )
}
