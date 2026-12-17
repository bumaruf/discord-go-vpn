import { Download } from 'lucide-react'
import type { ReactNode } from 'react'
import { BrandMark } from '@/components/ui/brand-mark'
import { Button } from '@/components/ui/button'
import { DOWNLOAD_URL } from '@/lib/app-links'

/** The frame of the pages anyone with a link opens: invite, room and email authorization. */
export function PublicShell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-screen flex-col">
      <header className="border-b bg-background">
        <div className="mx-auto flex h-14 max-w-6xl items-center gap-3 px-4 sm:px-6">
          <span className="flex items-center gap-2.5 text-sm font-medium">
            <BrandMark />
            Shade
          </span>
          <Button asChild variant="outline" className="ml-auto">
            <a href={DOWNLOAD_URL} target="_blank" rel="noreferrer">
              <Download aria-hidden />
              Baixar o app
            </a>
          </Button>
        </div>
      </header>
      <main className="flex flex-1 items-center justify-center px-4 py-12">
        <div className="w-full max-w-[400px]">{children}</div>
      </main>
    </div>
  )
}
