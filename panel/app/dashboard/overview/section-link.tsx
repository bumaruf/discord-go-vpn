import Link from 'next/link'
import type { ReactNode } from 'react'

/** Taller on a phone for the finger, without moving the title beside it. */
export function SectionLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <Link
      href={href}
      className="rounded text-xs outline-none hover:text-foreground hover:underline focus-visible:ring-2 focus-visible:ring-ring max-sm:-my-3.5 max-sm:py-3.5"
    >
      {children}
    </Link>
  )
}
