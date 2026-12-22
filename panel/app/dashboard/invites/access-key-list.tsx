'use client'

import {
  Ban,
  Check,
  Copy,
  Ellipsis,
  KeyRound,
  MessageSquareText,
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
import { createAccessKey } from './access-key-actions'
import { accessKeyDeletionText, accessKeyMessage } from './access-key-texts'

export type AccessKeyState = 'active' | 'revoked' | 'expired' | 'full'

export interface AccessKeyRow {
  id: string
  label: string
  value: string
  group: boolean
  signups: number
  maxSignups: number | null
  expires: string | null
  state: AccessKeyState
}

const STATE_LABEL: Record<AccessKeyState, string> = {
  active: 'Ativa',
  revoked: 'Revogada',
  expired: 'Vencida',
  full: 'Sem vagas',
}

export function AccessKeyList({ keys }: { keys: AccessKeyRow[] }) {
  const [pending, startTransition] = useTransition()
  const [deleting, setDeleting] = useState<AccessKeyRow | null>(null)
  const deletion = deleting ? accessKeyDeletionText(deleting) : null

  function run(action: () => Promise<ActionResult>) {
    startTransition(async () => toastResult(await action()))
  }

  return (
    <>
      <PageHeader
        title={ROUTES.invites.title}
        description="Chaves de acesso: quem recebe uma cria a conta no app, com o próprio e-mail. Depois, só o e-mail basta em qualquer dispositivo."
        actions={keys.length > 0 ? <NewAccessKeyDialog /> : null}
      />

      {keys.length === 0 ? (
        <Card>
          <Empty className="py-16">
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <KeyRound />
              </EmptyMedia>
              <EmptyTitle>Nenhuma chave de acesso ainda</EmptyTitle>
              <EmptyDescription>
                Crie uma chave e mande para quem vai usar: individual para uma pessoa, de grupo para
                várias.
              </EmptyDescription>
            </EmptyHeader>
            <EmptyContent>
              <NewAccessKeyDialog />
            </EmptyContent>
          </Empty>
        </Card>
      ) : (
        <Card className="py-0 [&_td]:px-4 [&_td]:py-3 [&_th]:px-4">
          <Table className="table-fixed">
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead className="h-10 text-muted-foreground">Chave</TableHead>
                <TableHead className="hidden h-10 w-28 text-muted-foreground sm:table-cell">
                  Tipo
                </TableHead>
                <TableHead className="h-10 w-24 text-muted-foreground">Pessoas</TableHead>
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
              {keys.map((key) => (
                <TableRow
                  key={key.id}
                  className={cn(key.state !== 'active' && 'text-muted-foreground')}
                >
                  <TableCell>
                    <div className="flex min-w-0 flex-col">
                      <span className="truncate font-medium">{key.label}</span>
                      <span className="truncate font-mono text-xs text-muted-foreground">
                        {key.value}
                      </span>
                    </div>
                  </TableCell>
                  <TableCell className="hidden sm:table-cell">
                    <span className="flex items-center gap-2 text-sm">
                      {key.group ? (
                        <Users className="size-4" aria-hidden />
                      ) : (
                        <User className="size-4" aria-hidden />
                      )}
                      {key.group ? 'Grupo' : 'Individual'}
                    </span>
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {key.signups}
                    {key.maxSignups !== null ? `/${key.maxSignups}` : ''}
                  </TableCell>
                  <TableCell className="hidden text-sm md:table-cell">
                    {key.expires ?? 'Sem validade'}
                  </TableCell>
                  <TableCell>
                    <Badge variant={key.state === 'active' ? 'secondary' : 'outline'}>
                      {STATE_LABEL[key.state]}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    <div className="flex justify-end gap-1">
                      <CopyButton text={key.value} label={`Copiar a chave ${key.label}`} />
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon"
                            disabled={pending}
                            aria-label={`Ações de ${key.label}`}
                          >
                            <Ellipsis />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end" className="w-auto">
                          <DropdownMenuItem onSelect={() => copyMessage(key.value)}>
                            <MessageSquareText />
                            Copiar mensagem
                          </DropdownMenuItem>
                          {key.state === 'revoked' ? (
                            <DropdownMenuItem onSelect={() => run(() => reactivateInvite(key.id))}>
                              <RotateCcw />
                              Reativar
                            </DropdownMenuItem>
                          ) : (
                            <DropdownMenuItem onSelect={() => run(() => revokeInvite(key.id))}>
                              <Ban />
                              Revogar
                            </DropdownMenuItem>
                          )}
                          <DropdownMenuItem variant="destructive" onSelect={() => setDeleting(key)}>
                            <Trash2 />
                            Excluir chave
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
              Excluir chave
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
      <p className="text-sm text-muted-foreground">
        Revogar uma chave impede contas novas; quem já criou a sua continua entrando. Para tirar o
        acesso de alguém, suspenda a conta em {ROUTES.accounts.title}.
      </p>
    </>
  )
}

async function copyMessage(key: string) {
  try {
    await navigator.clipboard.writeText(accessKeyMessage(key))
    toast.success('Mensagem copiada')
  } catch {
    toast.error('Não copiei. Copie a chave e escreva à mão.')
  }
}

function CopyButton({
  text,
  label,
  variant = 'icon',
}: {
  text: string
  label: string
  variant?: 'icon' | 'default' | 'outline'
}) {
  const [copied, setCopied] = useState(false)
  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      setCopied(true)
      setTimeout(() => setCopied(false), 1600)
    } catch {
      toast.error('Não copiei. Selecione o texto e copie à mão.')
    }
  }
  if (variant !== 'icon') {
    return (
      <Button variant={variant} onClick={copy}>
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

function NewAccessKeyDialog() {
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
          Nova chave de acesso
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        {created ? (
          <div className="flex flex-col gap-5">
            <DialogHeader>
              <DialogTitle>Chave pronta</DialogTitle>
              <DialogDescription>
                Mande para quem vai usar. A chave fica na lista: dá para copiar de novo quando
                quiser.
              </DialogDescription>
            </DialogHeader>
            <code className="block rounded-md border bg-muted/40 px-3 py-4 text-center font-mono text-lg tracking-wide select-all">
              {created}
            </code>
            <div className="flex flex-col gap-2">
              <p className="text-sm font-medium">Mensagem para mandar</p>
              <p className="rounded-md border px-3 py-2.5 text-sm wrap-anywhere whitespace-pre-line text-muted-foreground select-all">
                {accessKeyMessage(created)}
              </p>
            </div>
            <DialogFooter>
              <CopyButton text={created} label="Copiar só a chave" variant="outline" />
              <CopyButton
                text={accessKeyMessage(created)}
                label="Copiar mensagem"
                variant="default"
              />
            </DialogFooter>
          </div>
        ) : (
          <form
            className="flex flex-col gap-5"
            action={(formData) =>
              startTransition(async () => {
                const result = await createAccessKey(formData)
                if (result.ok) setCreated(result.key)
                else toastResult(result)
              })
            }
          >
            <DialogHeader>
              <DialogTitle>Nova chave de acesso</DialogTitle>
              <DialogDescription>
                Quem recebe a chave cria a conta no app, com o próprio e-mail.
              </DialogDescription>
            </DialogHeader>

            <div className="flex flex-col gap-2">
              <Label htmlFor="key-label">Para quem é</Label>
              <Input
                id="key-label"
                name="label"
                placeholder="Ex.: Ana, galera do Valheim"
                maxLength={60}
                autoComplete="off"
                required
                disabled={pending}
              />
            </div>

            <div className="flex flex-col gap-2">
              <Label id="key-kind-label">Tipo</Label>
              <RadioGroup
                name="kind"
                value={group ? 'global' : 'individual'}
                onValueChange={(value) => setGroup(value === 'global')}
                aria-labelledby="key-kind-label"
                className="grid-cols-1 sm:grid-cols-2"
                disabled={pending}
              >
                {[
                  {
                    value: 'individual',
                    title: 'Individual',
                    text: 'Vale para uma pessoa.',
                    icon: User,
                  },
                  {
                    value: 'global',
                    title: 'Grupo',
                    text: 'Várias pessoas com a mesma chave.',
                    icon: Users,
                  },
                ].map((option) => (
                  <Label
                    key={option.value}
                    htmlFor={`key-kind-${option.value}`}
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
                      <RadioGroupItem id={`key-kind-${option.value}`} value={option.value} />
                    </span>
                    <span className="text-sm text-muted-foreground">{option.text}</span>
                  </Label>
                ))}
              </RadioGroup>
            </div>

            {group ? (
              <div className="flex flex-col gap-2">
                <Label htmlFor="key-max">Número de pessoas</Label>
                <Input
                  id="key-max"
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
              <Label htmlFor="key-validity">Validade</Label>
              <select
                id="key-validity"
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
                {pending ? 'Criando…' : 'Criar chave'}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}
