import { redirect } from 'next/navigation'
import { LiveProvider } from '@/components/live-provider'
import { Toaster } from '@/components/ui/sonner'
import { requireAdmin } from '@/lib/require-admin'
import { readDevices } from '@/lib/devices'
import { connectionTokens, readInvites } from '@/lib/invites'
import { Header } from './header'
import { RegistryProvider } from './registry-provider'
import type { Registry } from './v1/v1-usage'

/** Checked here too: the proxy only routes, and its matcher can change. */
export default async function PanelLayout({ children }: { children: React.ReactNode }) {
  const admin = await requireAdmin()
  if (!admin.ok) redirect('/login')

  return (
    <LiveProvider>
      <RegistryProvider registry={readRegistry()}>
        <div className="flex min-h-screen flex-col">
          <Header />
          <main className="mx-auto flex w-full max-w-6xl flex-1 flex-col gap-8 px-4 py-8 sm:px-6 sm:py-10">
            {children}
          </main>
        </div>
        <Toaster position="bottom-right" />
      </RegistryProvider>
    </LiveProvider>
  )
}

async function readRegistry(): Promise<Registry> {
  const [directory, invites] = await Promise.all([readDevices(), readInvites()])
  return {
    devices: directory?.devices ?? null,
    tokens: invites ? connectionTokens(invites).length : null,
  }
}
