import { LiveProvider } from '@/components/live-provider'
import { Toaster } from '@/components/ui/sonner'
import { requireAdminPage } from '@/lib/require-admin'
import { Header } from './header'

/** Checked here too: the proxy only routes, and its matcher can change. */
export default async function PanelLayout({ children }: { children: React.ReactNode }) {
  const { name, email } = await requireAdminPage()

  return (
    <LiveProvider>
      <div className="flex min-h-screen flex-col">
        <Header admin={{ name: name ?? email ?? 'Administrador', email: email ?? '' }} />
        <main className="mx-auto flex w-full max-w-[1200px] flex-1 flex-col gap-6 px-4 pt-5 pb-10 sm:px-6 sm:pt-7 sm:pb-12">
          {children}
        </main>
      </div>
      <Toaster position="bottom-right" />
    </LiveProvider>
  )
}
