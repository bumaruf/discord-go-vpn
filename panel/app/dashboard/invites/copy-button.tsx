'use client'

import { Copy } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { accessKeyMessage } from './access-key-texts'
import type { AccessKeyRow } from './access-key-view'

type Variant = 'default' | 'outline'

async function copy(text: string, copied: string, failed: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success(copied)
  } catch {
    toast.error(failed)
  }
}

/** For a text that is on screen, so it can be copied by hand when the clipboard refuses. */
export function CopyTextButton({
  text,
  label,
  copied,
  variant,
}: {
  text: string
  label: string
  copied: string
  variant: Variant
}) {
  return (
    <Button
      variant={variant}
      onClick={() => copy(text, copied, 'Não copiei. Selecione o texto e copie à mão.')}
    >
      {variant === 'default' ? <Copy aria-hidden /> : null}
      {label}
    </Button>
  )
}

/** The message of a key on the list, where only the key itself is on screen. */
export function CopyMessageButton({
  accessKey,
  variant,
}: {
  accessKey: AccessKeyRow
  variant: Variant
}) {
  return (
    <Button
      variant={variant}
      aria-label={`Copiar mensagem da chave ${accessKey.label}`}
      onClick={() =>
        copy(
          accessKeyMessage(accessKey.code),
          'Mensagem copiada',
          'Não copiei. Copie a chave e escreva à mão.',
        )
      }
    >
      <Copy aria-hidden />
      Copiar mensagem
    </Button>
  )
}
