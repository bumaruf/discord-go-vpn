'use client'

import Link from 'next/link'
import { useState, useTransition } from 'react'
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
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { toastResult } from '@/lib/toast-result'
import { ROUTES } from '../routes'
import { blockDevice, unblockDevice } from './actions'
import { deviceName } from './device-name'
import type { ListedDevice } from './listed-devices'

export function DeviceActions({ device }: { device: ListedDevice }) {
  const [pending, startTransition] = useTransition()
  const [confirming, setConfirming] = useState(false)
  const { deviceId } = device

  // A device the database never registered, and without an invite, has nothing to act on.
  if (!deviceId && !device.inviteId) return null

  const run = (change: typeof blockDevice) =>
    startTransition(async () => toastResult(await change(deviceId!)))

  return (
    <Card>
      <CardHeader>
        <CardTitle>Ações</CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col divide-y">
        {deviceId && device.blockedAt ? (
          <ActionRow
            title="Desbloquear dispositivo"
            description="Volta a aceitar a conexão deste dispositivo. Ele reconecta sozinho na próxima tentativa."
          >
            <Button variant="outline" disabled={pending} onClick={() => run(unblockDevice)}>
              {pending ? 'Desbloqueando…' : 'Desbloquear'}
            </Button>
          </ActionRow>
        ) : deviceId ? (
          <ActionRow
            title="Bloquear dispositivo"
            description="Derruba a conexão e recusa as próximas até você desbloquear. O convite e os outros dispositivos dele continuam funcionando."
          >
            <Button variant="outline" disabled={pending} onClick={() => setConfirming(true)}>
              {pending ? 'Bloqueando…' : 'Bloquear'}
            </Button>
          </ActionRow>
        ) : null}

        {device.inviteId ? (
          <ActionRow
            title="Revogar o convite"
            description="Tira o acesso de vez, de todos os dispositivos que entraram pelo mesmo convite. A revogação é feita na página de convites."
          >
            <Button variant="destructive" asChild>
              <Link href={ROUTES.invites.href}>Abrir convites</Link>
            </Button>
          </ActionRow>
        ) : null}
      </CardContent>

      <AlertDialog open={confirming} onOpenChange={setConfirming}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Bloquear {deviceName(device)}?</AlertDialogTitle>
            <AlertDialogDescription>
              {device.peer
                ? 'A conexão dele cai na hora e as próximas são recusadas'
                : 'As próximas conexões dele são recusadas'}{' '}
              até você desbloquear. O histórico de consumo continua no painel.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancelar</AlertDialogCancel>
            <AlertDialogAction variant="destructive" onClick={() => run(blockDevice)}>
              Bloquear dispositivo
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Card>
  )
}

function ActionRow({
  title,
  description,
  children,
}: {
  title: string
  description: string
  children: React.ReactNode
}) {
  return (
    <div className="flex flex-col gap-3 py-4 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:justify-between sm:gap-8">
      <div className="flex max-w-prose flex-col gap-1">
        <p className="text-sm font-medium">{title}</p>
        <p className="text-sm text-muted-foreground">{description}</p>
      </div>
      <div className="shrink-0">{children}</div>
    </div>
  )
}
