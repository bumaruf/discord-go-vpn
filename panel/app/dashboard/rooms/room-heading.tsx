'use client'

import { Trash2 } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { InlineConfirm } from '@/components/ui/inline-confirm'
import { useAction } from '@/hooks/use-action'
import { ROUTES } from '../routes'
import { deleteRoom } from './actions'

/** The room's name and the one thing an admin does to it. */
export function RoomHeading({
  id,
  name,
  description,
}: {
  id: string
  name: string
  description: string
}) {
  const router = useRouter()
  const { pending, run } = useAction()
  const [confirmation, setConfirmation] = useState<'unasked' | 'open' | 'cancelled'>('unasked')

  function confirm() {
    run(
      () => deleteRoom(id, name),
      () => router.replace(ROUTES.rooms.href),
    )
  }

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3">
        <div className="flex min-w-0 flex-[1_1_260px] flex-col gap-0.5">
          <h2 className="text-[22px]/7 font-semibold tracking-tight wrap-anywhere">{name}</h2>
          <p className="text-[13px] text-muted-foreground">{description}</p>
        </div>
        {confirmation === 'open' ? null : (
          <Button
            variant="destructive"
            // Cancelling brings the button back, and the focus with it.
            autoFocus={confirmation === 'cancelled'}
            onClick={() => setConfirmation('open')}
          >
            <Trash2 />
            Apagar sala
          </Button>
        )}
      </div>
      {confirmation === 'open' ? (
        <InlineConfirm
          title={`Apagar ${name}?`}
          confirmLabel="Apagar sala"
          pending={pending}
          onConfirm={confirm}
          onCancel={() => setConfirmation('cancelled')}
        >
          Todo mundo sai da sala e a rede dela some dos apps em até um minuto. Não dá para desfazer:
          para voltar, alguém cria outra sala.
        </InlineConfirm>
      ) : null}
    </>
  )
}
