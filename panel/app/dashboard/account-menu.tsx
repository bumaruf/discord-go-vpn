'use client'

import { List, LogOut, SlidersHorizontal } from 'lucide-react'
import Link from 'next/link'
import { useTransition } from 'react'
import { Avatar } from '@/components/ui/avatar'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { signOutAdmin } from './actions'
import { ROUTES } from './routes'

export interface SignedInAdmin {
  name: string
  email: string
}

export function AccountMenu({ admin }: { admin: SignedInAdmin }) {
  const [pending, startTransition] = useTransition()

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label={`Menu da conta de ${admin.name}`}
        className="flex size-9 items-center justify-center rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ring max-sm:size-11"
      >
        <Avatar name={admin.name} self />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-62">
        <DropdownMenuLabel className="flex flex-col gap-0.5">
          <span className="truncate text-sm font-medium text-foreground">{admin.name}</span>
          <span className="truncate text-xs font-normal">{admin.email} · administrador</span>
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link href={ROUTES.audit.href}>
            <List />
            {ROUTES.audit.title}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <Link href={ROUTES.settings.href}>
            <SlidersHorizontal />
            {ROUTES.settings.title}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuItem
          variant="destructive"
          disabled={pending}
          onSelect={(event) => {
            event.preventDefault()
            startTransition(() => signOutAdmin())
          }}
        >
          <LogOut />
          {pending ? 'Saindo…' : 'Sair'}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
