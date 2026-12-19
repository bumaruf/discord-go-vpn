import { Download } from 'lucide-react'
import { headers } from 'next/headers'
import type { ComponentProps } from 'react'
import { Button } from '@/components/ui/button'
import { chooseDownload, type DownloadChoice } from '@/lib/downloads'
import { LinuxDownloadDialog } from './linux-download-dialog'

const LABELS: Record<DownloadChoice['system'], string> = {
  windows: 'Baixar para Windows',
  linux: 'Baixar para Linux',
  android: 'Baixar para Android',
  other: 'Baixar o app',
}

type Props = Pick<ComponentProps<typeof Button>, 'variant' | 'className'> & { label?: string }

/** "Baixar o app" for the system the visitor is on, read from the request's user agent. */
export async function DownloadButton({ label, ...button }: Props) {
  const choice = chooseDownload((await headers()).get('user-agent'))
  const text = label ?? LABELS[choice.system]

  if (choice.system === 'linux') {
    return <LinuxDownloadDialog choice={choice} label={text} {...button} />
  }
  return (
    <Button asChild {...button}>
      <a
        href={choice.url}
        {...(choice.system === 'other' ? { target: '_blank', rel: 'noreferrer' } : {})}
      >
        <Download aria-hidden />
        {text}
      </a>
    </Button>
  )
}
