'use client'

import { createContext, use } from 'react'
import type { Registry } from './v1/v1-usage'

const RegistryContext = createContext<Promise<Registry>>(
  Promise.resolve({ devices: null, invites: null }),
)

/** Mounted in the panel layout, which doesn't wait for the database to draw the page. */
export function RegistryProvider({
  registry,
  children,
}: {
  registry: Promise<Registry>
  children: React.ReactNode
}) {
  return <RegistryContext value={registry}>{children}</RegistryContext>
}

/** Suspends until the database answers. */
export function useRegistry(): Registry {
  return use(use(RegistryContext))
}
