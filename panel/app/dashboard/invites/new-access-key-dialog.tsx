'use client'

import { XIcon } from 'lucide-react'
import { useRef, useState, useTransition, type ReactNode, type RefObject } from 'react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Segmented } from '@/components/ui/segmented'
import { toastResult } from '@/lib/toast-result'
import { createAccessKey } from './access-key-actions'
import { accessKeyMessage } from './access-key-texts'
import { CopyTextButton } from './copy-button'
import {
  MAX_LABEL_LENGTH,
  MAX_PEOPLE,
  newKeySummary,
  UNLIMITED_PEOPLE,
  VALIDITY_DAYS,
} from './new-key'

const OTHER_PEOPLE = 'other'

const PEOPLE_OPTIONS = [
  ...['1', '5', '10'].map((value) => ({ value, label: value })),
  { value: OTHER_PEOPLE, label: 'Outro' },
  { value: UNLIMITED_PEOPLE, label: 'Sem limite' },
]

const VALIDITY_OPTIONS = VALIDITY_DAYS.map((days) => ({
  value: String(days),
  label: days === 0 ? 'Sem validade' : days === 1 ? '1 dia' : `${days} dias`,
}))

export function NewAccessKeyDialog({ onClose }: { onClose: () => void }) {
  const [created, setCreated] = useState<string | null>(null)
  const labelRef = useRef<HTMLInputElement>(null)

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent
        showCloseButton={false}
        onOpenAutoFocus={(event) => {
          event.preventDefault()
          labelRef.current?.focus()
        }}
        // Pinned at the top, so the number field doesn't move the whole dialog when it shows up.
        className="max-h-[calc(100dvh-2rem)] gap-0 overflow-y-auto rounded-2xl p-0 sm:top-[88px] sm:max-h-[calc(100dvh-104px)] sm:max-w-[520px] sm:translate-y-0"
        {...(created ? {} : { 'aria-describedby': undefined })}
      >
        <div className="flex items-center justify-between gap-3 border-b border-hairline py-4 pr-4 pl-5">
          <DialogTitle className="font-semibold">
            {created ? 'Chave pronta' : 'Nova chave de acesso'}
          </DialogTitle>
          <DialogClose asChild>
            <Button variant="ghost" size="icon" aria-label="Fechar">
              <XIcon />
            </Button>
          </DialogClose>
        </div>
        {created ? (
          <KeyReady code={created} />
        ) : (
          <NewKeyForm labelRef={labelRef} onCreated={setCreated} />
        )}
      </DialogContent>
    </Dialog>
  )
}

function NewKeyForm({
  labelRef,
  onCreated,
}: {
  labelRef: RefObject<HTMLInputElement | null>
  onCreated: (code: string) => void
}) {
  const [pending, startTransition] = useTransition()
  const [now] = useState(() => Date.now())
  const [choice, setChoice] = useState('1')
  const [typed, setTyped] = useState('')
  const [validity, setValidity] = useState('7')
  const people = choice === OTHER_PEOPLE ? typed : choice

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        const formData = new FormData(event.currentTarget)
        startTransition(async () => {
          const result = await createAccessKey(formData)
          if (result.ok) onCreated(result.key)
          else toastResult(result)
        })
      }}
    >
      <input type="hidden" name="people" value={people} />
      <input type="hidden" name="validity" value={validity} />

      <div className="flex flex-col gap-5 p-5">
        <div className="flex flex-col gap-1.5">
          <Label
            htmlFor="key-label"
            className="text-[13px]/[18px] font-normal text-muted-foreground"
          >
            Para quem é
          </Label>
          <Input
            ref={labelRef}
            id="key-label"
            name="label"
            placeholder="Ex.: Ana, galera do Valheim"
            maxLength={MAX_LABEL_LENGTH}
            autoComplete="off"
            required
            disabled={pending}
          />
        </div>

        <Choice title="Quantas pessoas">
          <Segmented
            label="Quantas pessoas"
            value={choice}
            options={PEOPLE_OPTIONS}
            onChange={setChoice}
            disabled={pending}
          />
          {choice === OTHER_PEOPLE ? (
            <Input
              type="number"
              inputMode="numeric"
              aria-label="Número de pessoas"
              placeholder={`1 a ${MAX_PEOPLE}`}
              min={1}
              max={MAX_PEOPLE}
              value={typed}
              onChange={(event) => setTyped(event.target.value)}
              autoFocus
              required
              disabled={pending}
              className="sm:w-40"
            />
          ) : null}
        </Choice>

        <Choice title="Validade">
          <Segmented
            label="Validade"
            value={validity}
            options={VALIDITY_OPTIONS}
            onChange={setValidity}
            disabled={pending}
          />
        </Choice>

        <p aria-live="polite" className="text-[13px] text-muted-foreground">
          {newKeySummary(
            people === UNLIMITED_PEOPLE ? null : Number(people),
            Number(validity),
            now,
          )}
        </p>
      </div>

      <DialogFooter className="mx-0 mb-0 px-5 py-3.5">
        <DialogClose asChild>
          <Button variant="ghost">Cancelar</Button>
        </DialogClose>
        <Button type="submit" disabled={pending}>
          {pending ? 'Criando…' : 'Criar chave'}
        </Button>
      </DialogFooter>
    </form>
  )
}

/** The options name themselves as a group, so the title is only for the eyes. */
function Choice({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <span aria-hidden className="text-[13px]/[18px] text-muted-foreground">
        {title}
      </span>
      {children}
    </div>
  )
}

function KeyReady({ code }: { code: string }) {
  const message = accessKeyMessage(code)
  return (
    <>
      <div className="flex flex-col gap-5 p-5">
        <DialogDescription>
          Mande esta mensagem para quem vai usar. A chave fica na lista: dá para copiar de novo
          quando quiser.
        </DialogDescription>
        <p className="rounded-xl border bg-background px-4 py-3.5 text-[13px]/[18px] wrap-anywhere whitespace-pre-line select-all">
          {message}
        </p>
      </div>
      <DialogFooter className="mx-0 mb-0 px-5 py-3.5">
        <CopyTextButton
          text={code}
          label="Copiar só a chave"
          copied="Chave copiada"
          variant="outline"
        />
        <CopyTextButton
          text={message}
          label="Copiar mensagem"
          copied="Mensagem copiada"
          variant="default"
        />
      </DialogFooter>
    </>
  )
}
