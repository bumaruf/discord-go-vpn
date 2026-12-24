'use client'

import { Search } from 'lucide-react'

export function PanelSearch() {
  return (
    <button
      type="button"
      aria-label="Buscar conta, e-mail, dispositivo ou IP"
      className="ml-auto flex h-9 min-w-0 items-center gap-2 rounded-lg border border-input bg-background px-3 text-left text-[13px] text-faint outline-none hover:border-[#363636] focus-visible:ring-2 focus-visible:ring-ring max-sm:size-11 max-sm:justify-center max-sm:border-transparent max-sm:px-0 max-sm:text-foreground sm:w-[300px]"
    >
      <Search className="size-[15px] shrink-0 max-sm:size-5" aria-hidden />
      <span className="truncate max-sm:hidden">Conta, e-mail, dispositivo ou IP</span>
    </button>
  )
}
