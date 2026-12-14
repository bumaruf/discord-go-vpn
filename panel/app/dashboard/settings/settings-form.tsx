'use client'

import { useTransition } from 'react'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { SETTINGS_LIMITS as LIMITS, type ServerSettings } from '@/lib/settings-limits'
import { toastResult } from '@/lib/toast-result'
import { saveSettings } from './actions'

function NumberField({
  id,
  label,
  help,
  value,
  limits,
  disabled,
}: {
  id: keyof typeof LIMITS
  label: string
  help: string
  value: number
  limits: { min: number; max: number }
  disabled: boolean
}) {
  return (
    <div className="flex flex-col gap-2">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        name={id}
        type="number"
        inputMode="numeric"
        min={limits.min}
        max={limits.max}
        defaultValue={value}
        required
        disabled={disabled}
        className="sm:w-32"
      />
      <p className="text-sm text-muted-foreground">{help}</p>
    </div>
  )
}

export function SettingsForm({ settings }: { settings: ServerSettings }) {
  const [pending, startTransition] = useTransition()

  return (
    <form
      className="flex flex-col gap-6"
      action={(formData) => startTransition(async () => toastResult(await saveSettings(formData)))}
    >
      <Card>
        <CardHeader>
          <CardTitle>Salas</CardTitle>
          <CardDescription>
            Valem para salas novas; as que existem mantêm o limite delas.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-6">
          <div className="flex flex-col gap-2">
            <Label id="room-creation-label">Quem cria salas</Label>
            <RadioGroup
              name="roomCreation"
              defaultValue={settings.room_creation}
              aria-labelledby="room-creation-label"
              disabled={pending}
            >
              <Label htmlFor="rc-everyone" className="flex items-center gap-2 font-normal">
                <RadioGroupItem id="rc-everyone" value="everyone" />
                Qualquer conta
              </Label>
              <Label htmlFor="rc-admins" className="flex items-center gap-2 font-normal">
                <RadioGroupItem id="rc-admins" value="admins" />
                Só administradores
              </Label>
            </RadioGroup>
          </div>
          <NumberField
            id="roomsPerAccount"
            label="Salas por conta"
            help="Quantas salas uma conta pode ter como dona."
            value={settings.rooms_per_account}
            limits={LIMITS.roomsPerAccount}
            disabled={pending}
          />
          <NumberField
            id="defaultMaxMembers"
            label="Pessoas por sala (padrão)"
            help="O limite que uma sala nova sugere; o dono pode mudar de 2 a 253."
            value={settings.default_max_members}
            limits={LIMITS.defaultMaxMembers}
            disabled={pending}
          />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Discord</CardTitle>
          <CardDescription>O túnel do Discord de quem entra com conta.</CardDescription>
        </CardHeader>
        <CardContent>
          <NumberField
            id="accountMaxLeases"
            label="Dispositivos ao mesmo tempo por conta"
            help="Quantos dispositivos da mesma conta usam o túnel do Discord juntos. Os convites antigos mantêm o limite deles."
            value={settings.account_max_leases}
            limits={LIMITS.accountMaxLeases}
            disabled={pending}
          />
        </CardContent>
        <CardFooter className="justify-end border-t">
          <Button type="submit" disabled={pending}>
            {pending ? 'Salvando…' : 'Salvar configurações'}
          </Button>
        </CardFooter>
      </Card>
    </form>
  )
}
