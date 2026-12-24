'use client'

import { Check, Copy, Download } from 'lucide-react'
import { type ComponentProps, useState } from 'react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import type { DownloadChoice, LinuxPackage } from '@/lib/downloads'

const PACKAGE_NAMES: Record<LinuxPackage['format'], { distro: string; extension: string }> = {
  deb: { distro: 'Debian e Ubuntu', extension: '.deb' },
  rpm: { distro: 'Fedora', extension: '.rpm' },
  arch: { distro: 'Arch', extension: '.pkg.tar.zst' },
}

type Props = Pick<ComponentProps<typeof Button>, 'variant' | 'className'> & {
  choice: Extract<DownloadChoice, { system: 'linux' }>
  label: string
}

export function LinuxDownloadDialog({ choice, label, ...button }: Props) {
  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button {...button}>
          <Download aria-hidden />
          {label}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Shade para Linux</DialogTitle>
          <DialogDescription>
            Cole no terminal: o comando baixa a versão mais nova e instala o Shade com o serviço.
          </DialogDescription>
        </DialogHeader>
        <div className="flex items-start gap-2">
          <code className="flex-1 rounded-md border bg-muted/40 px-3 py-2.5 font-mono text-xs break-all select-all">
            {choice.command}
          </code>
          <CopyCommand command={choice.command} />
        </div>
        <div className="flex flex-col gap-2 border-t pt-4">
          <p className="font-medium">Ou baixe o pacote da sua distro</p>
          <div className="grid gap-2 sm:grid-cols-3">
            {choice.packages.map(({ format, url }) => (
              <Button
                key={format}
                asChild
                variant="outline"
                className="h-auto flex-col gap-1.5 py-2 max-sm:h-auto"
              >
                <a href={url}>
                  <span>{PACKAGE_NAMES[format].distro}</span>
                  <span className="font-mono text-xs text-muted-foreground">
                    {PACKAGE_NAMES[format].extension}
                  </span>
                </a>
              </Button>
            ))}
          </div>
          <p className="text-xs text-muted-foreground">
            Os pacotes são para PCs x86-64 e já instalam o WebKitGTK 6, que a janela do Shade usa.
          </p>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function CopyCommand({ command }: { command: string }) {
  const [copied, setCopied] = useState(false)
  async function copy() {
    try {
      await navigator.clipboard.writeText(command)
      setCopied(true)
      setTimeout(() => setCopied(false), 1600)
    } catch {
      // The command stays selectable, so copying by hand still works.
    }
  }
  return (
    <Button variant="outline" size="icon" onClick={copy} aria-label="Copiar o comando">
      {copied ? <Check /> : <Copy />}
    </Button>
  )
}
