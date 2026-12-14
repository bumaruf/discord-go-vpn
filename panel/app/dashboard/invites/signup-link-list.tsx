'use client'

import {
  Ban,
  Check,
  Copy,
  Ellipsis,
  Link2,
  Plus,
  RotateCcw,
  Trash2,
  User,
  Users,
} from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useState, useTransition } from 'react'
import { toast } from 'sonner'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { PageHeader } from '@/components/ui/page-header'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import type { ActionResult } from '@/lib/action-result'
import { toastResult } from '@/lib/toast-result'
import { cn } from '@/lib/utils'
import { ROUTES } from '../routes'
import { deleteInvite, reactivateInvite, revokeInvite } from './actions'
import { createSignupLink } from './signup-actions'
import { signupLinkDeletionText } from './signup-link-deletion-text'

export type SignupLinkState = 'active' | 'revoked' | 'expired' | 'full'

export interface SignupLinkRow {
  id: string
  label: string
  url: string
  group: boolean
  signups: number
  maxSignups: number | null
  expires: string | null
  state: SignupLinkState
}

const STATE_LABEL: Record<SignupLinkState, string> = {
  active: 'Ativo',
  revoked: 'Revogado',
  expired: 'Expirado',
  full: 'Sem vagas',
}

export function SignupLinkList({ links }: { links: SignupLinkRow[] }) {
  const [pending, startTransition] = useTransition()
  const [deleting, setDeleting] = useState<SignupLinkRow | null>(null)
  const deletion = deleting ? signupLinkDeletionText(deleting) : null

  function run(action: () => Promise<ActionResult>) {
    startTransition(async () => toastResult(await action()))
  }

  return (
    <>
      <PageHeader
        title={ROUTES.invites.title}
        description="Links de convite: quem abre cria a conta com o próprio e-mail. Depois, entra por e-mail em qualquer dispositivo."
        actions={links.length > 0 ? <NewSignupLinkDialog /> : null}
      />

      {links.length === 0 ? (
        <Card>
          <Empty className="py-16">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <Link2 />
              </EmptyMedia>
              <EmptyTitle>Nenhum link de convite ainda</EmptyTitle>
              <EmptyDescription>
                Crie um link e mande para quem vai usar: individual para uma pessoa, de grupo para
                várias.
              </EmptyDescription>
            </EmptyHeader>
            <EmptyContent>
              <NewSignupLinkDialog />
            </EmptyContent>
          </Empty>
        </Card>
      ) : (
        <Card className="py-0 [&_td]:px-4 [&_td]:py-3 [&_th]:px-4">
          <Table className="table-fixed">
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead className="h-10 text-muted-foreground">Link</TableHead>
                <TableHead className="hidden h-10 w-28 text-muted-foreground sm:table-cell">
                  Tipo
                </TableHead>
                <TableHead className="h-10 w-24 text-muted-foreground">Cadastros</TableHead>
                <TableHead className="hidden h-10 w-28 text-muted-foreground md:table-cell">
                  Validade
                </TableHead>
                <TableHead className="h-10 w-28 text-muted-foreground">Estado</TableHead>
                <TableHead className="h-10 w-24">
                  <span className="sr-only">Ações</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {links.map((link) => (
                <TableRow
                  key={link.id}
                  className={cn(link.state !== 'active' && 'text-muted-foreground')}
                >
                  <TableCell>
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate font-medium">{link.label}</span>
                      <span className="truncate font-mono text-xs text-muted-foreground">
                        {link.url}
                      </span>
                    </div>
                  </TableCell>
                  <TableCell className="hidden sm:table-cell">
                    <span className="flex items-center gap-2 text-sm">
                      {link.group ? (
                        <Users className="size-4" aria-hidden />
                      ) : (
                        <User className="size-4" aria-hidden />
                      )}
                      {link.group ? 'Grupo' : 'Individual'}
                    </span>
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {link.signups}
                    {link.maxSignups !== null ? `/${link.maxSignups}` : ''}
                  </TableCell>
                  <TableCell className="hidden text-sm md:table-cell">
                    {link.expires ?? 'Sem validade'}
                  </TableCell>
                  <TableCell>
                    <Badge variant={link.state === 'active' ? 'secondary' : 'outline'}>
                      {STATE_LABEL[link.state]}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    <div className="flex justify-end gap-1">
                      <CopyButton text={link.url} label={`Copiar o link de ${link.label}`} />
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon"
                            disabled={pending}
                            aria-label={`Ações de ${link.label}`}
                          >
                            <Ellipsis />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end">
                          {link.state === 'revoked' ? (
                            <DropdownMenuItem onSelect={() => run(() => reactivateInvite(link.id))}>
                              <RotateCcw />
                              Reativar
                            </DropdownMenuItem>
                          ) : (
                            <DropdownMenuItem onSelect={() => run(() => revokeInvite(link.id))}>
                              <Ban />
                              Revogar
                            </DropdownMenuItem>
                          )}
                          <DropdownMenuItem
                            variant="destructive"
                            onSelect={() => setDeleting(link)}
                          >
                            <Trash2 />
                            Excluir link
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>
      )}
      <AlertDialog
        open={deleting !== null}
        onOpenChange={(open) => {
          if (!open) setDeleting(null)
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{deletion?.title}</AlertDialogTitle>
            <AlertDialogDescription>{deletion?.description}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancelar</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={() => {
                if (deleting) run(() => deleteInvite(deleting.id))
              }}
            >
              Excluir link
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
      <p className="text-sm text-muted-foreground">
        Revogar um link impede novos cadastros; quem já criou a conta continua entrando. Para tirar
        o acesso de alguém, suspenda a conta em {ROUTES.accounts.title}.
      </p>
    </>
  )
}

function CopyButton({
  text,
  label,
  wide = false,
}: {
  text: string
  label: string
  wide?: boolean
}) {
  const [copied, setCopied] = useState(false)
  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      setCopied(true)
      setTimeout(() => setCopied(false), 1600)
    } catch {
      toast.error('Não copiei. Selecione o link e copie à mão.')
    }
  }
  if (wide) {
    return (
      <Button onClick={copy}>
        {copied ? <Check aria-hidden /> : <Copy aria-hidden />}
        {copied ? 'Copiado' : label}
      </Button>
    )
  }
  return (
    <Button variant="ghost" size="icon" onClick={copy} aria-label={label}>
      {copied ? <Check /> : <Copy />}
    </Button>
  )
}

function NewSignupLinkDialog() {
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [created, setCreated] = useState<string | null>(null)
  const [group, setGroup] = useState(false)
  const [pending, startTransition] = useTransition()

  function onOpenChange(next: boolean) {
    setOpen(next)
    if (next) return
    if (created) router.refresh()
    setCreated(null)
    setGroup(false)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogTrigger asChild>
        <Button size="lg">
          <Plus aria-hidden />
          Novo link de convite
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        {created ? (
          <div className="flex flex-col gap-5">
            <DialogHeader>
              <DialogTitle>Link pronto</DialogTitle>
              <DialogDescription>
                Mande para quem vai usar. O link fica guardado aqui: dá para copiar de novo quando
                quiser.
              </DialogDescription>
            </DialogHeader>
            <code className="block rounded-md border bg-muted/40 px-3 py-2.5 font-mono text-sm break-all select-all">
              {created}
            </code>
            <DialogFooter>
              <Button variant="outline" onClick={() => onOpenChange(false)}>
                Concluir
              </Button>
              <CopyButton text={created} label="Copiar link" wide />
            </DialogFooter>
          </div>
        ) : (
          <form
            className="flex flex-col gap-5"
            action={(formData) =>
              startTransition(async () => {
                const result = await createSignupLink(formData)
                if (result.ok) setCreated(result.url)
                else toastResult(result)
              })
            }
          >
            <DialogHeader>
              <DialogTitle>Novo link de convite</DialogTitle>
              <DialogDescription>
                Um link de convite. Quem abrir baixa o app e cria a conta com o próprio e-mail.
              </DialogDescription>
            </DialogHeader>

            <div className="flex flex-col gap-2">
              <Label htmlFor="link-label">Para quem é</Label>
              <Input
                id="link-label"
                name="label"
                placeholder="Ex.: Ana, galera do Valheim"
                maxLength={60}
                autoComplete="off"
                required
                disabled={pending}
              />
            </div>

            <div className="flex flex-col gap-2">
              <Label id="link-kind-label">Tipo</Label>
              <RadioGroup
                name="kind"
                value={group ? 'global' : 'individual'}
                onValueChange={(value) => setGroup(value === 'global')}
                aria-labelledby="link-kind-label"
                className="grid-cols-1 sm:grid-cols-2"
                disabled={pending}
              >
                {[
                  {
                    value: 'individual',
                    title: 'Individual',
                    text: 'Vale um cadastro.',
                    icon: User,
                  },
                  {
                    value: 'global',
                    title: 'Grupo',
                    text: 'Vários cadastros com o mesmo link.',
                    icon: Users,
                  },
                ].map((option) => (
                  <Label
                    key={option.value}
                    htmlFor={`link-kind-${option.value}`}
                    className={cn(
                      'flex cursor-pointer flex-col items-start gap-2 rounded-lg border p-3 font-normal transition-colors hover:bg-muted/50',
                      (group ? 'global' : 'individual') === option.value &&
                        'border-primary bg-muted/50',
                    )}
                  >
                    <span className="flex w-full items-center justify-between">
                      <span className="flex items-center gap-2 font-medium">
                        <option.icon className="size-4 text-muted-foreground" aria-hidden />
                        {option.title}
                      </span>
                      <RadioGroupItem id={`link-kind-${option.value}`} value={option.value} />
                    </span>
                    <span className="text-sm text-muted-foreground">{option.text}</span>
                  </Label>
                ))}
              </RadioGroup>
            </div>

            {group ? (
              <div className="flex flex-col gap-2">
                <Label htmlFor="link-max">Cadastros</Label>
                <Input
                  id="link-max"
                  name="maxSignups"
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={1000}
                  placeholder="Sem limite"
                  disabled={pending}
                  className="sm:w-40"
                />
              </div>
            ) : null}

            <div className="flex flex-col gap-2">
              <Label htmlFor="link-validity">Validade</Label>
              <select
                id="link-validity"
                name="validity"
                defaultValue="7"
                disabled={pending}
                className="h-9 rounded-md border bg-transparent px-3 text-sm sm:w-48"
              >
                <option value="1">1 dia</option>
                <option value="7">7 dias</option>
                <option value="30">30 dias</option>
                <option value="0">Sem validade</option>
              </select>
            </div>

            <DialogFooter>
              <Button type="submit" disabled={pending}>
                {pending ? 'Criando…' : 'Criar link'}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}
