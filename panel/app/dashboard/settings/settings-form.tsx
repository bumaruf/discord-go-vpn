'use client'

import { useRef, useState, useTransition } from 'react'
import { Button } from '@/components/ui/button'
import { Notice } from '@/components/ui/notice'
import { Segmented, type SegmentedOption } from '@/components/ui/segmented'
import {
  NUMBER_LABEL,
  ROOM_CREATION_LABEL,
  SETTINGS_LIMITS,
  type NumberSetting,
  type ServerSettings,
} from '@/lib/settings-limits'
import { toastResult } from '@/lib/toast-result'
import { saveSettings } from './actions'
import { NumberStepper } from './number-stepper'
import { SettingList, SettingRow } from './setting-row'
import {
  draftErrors,
  draftOf,
  settingsChanges,
  type SettingsChange,
  type SettingsDraft,
} from './settings-draft'

type RoomCreation = ServerSettings['room_creation']

const range = ({ min, max }: { min: number; max: number }) => `de ${min} a ${max}`

const ROOM_CREATION_OPTIONS: SegmentedOption<RoomCreation>[] = [
  { value: 'everyone', label: ROOM_CREATION_LABEL.everyone },
  { value: 'admins', label: ROOM_CREATION_LABEL.admins },
]

export function SettingsForm({ settings }: { settings: ServerSettings }) {
  const form = useRef<HTMLFormElement>(null)
  const [pending, startTransition] = useTransition()
  const [draft, setDraft] = useState(() => draftOf(settings))
  const changes = settingsChanges(settings, draft)
  const errors = draftErrors(draft)
  const invalid = Object.keys(errors) as NumberSetting[]

  function change(changed: Partial<SettingsDraft>) {
    setDraft((current) => ({ ...current, ...changed }))
  }

  function save() {
    if (pending || invalid.length > 0 || changes.length === 0) return
    startTransition(async () => {
      const result = await saveSettings(draft)
      toastResult(result)
      // The notice goes away with the button that had the focus.
      if (result.ok) form.current?.focus()
    })
  }

  function discard() {
    setDraft(draftOf(settings))
    form.current?.focus()
  }

  const numberRow = (setting: NumberSetting, help: string) => {
    const error = errors[setting]
    return (
      <SettingRow
        title={<label htmlFor={setting}>{NUMBER_LABEL[setting]}</label>}
        help={
          <span id={`${setting}-help`} className={error && 'text-danger'}>
            {error ?? help}
          </span>
        }
      >
        <NumberStepper
          id={setting}
          label={NUMBER_LABEL[setting]}
          describedBy={`${setting}-help`}
          value={draft[setting]}
          limits={SETTINGS_LIMITS[setting]}
          invalid={error !== undefined}
          disabled={pending}
          onChange={(value) => change({ [setting]: value })}
        />
      </SettingRow>
    )
  }

  return (
    <form
      ref={form}
      tabIndex={-1}
      aria-label="Limites do servidor"
      noValidate
      className="flex flex-col outline-none"
      onSubmit={(event) => {
        event.preventDefault()
        save()
      }}
    >
      <div className="flex flex-col gap-6">
        <SettingList title="Salas">
          <SettingRow title="Quem cria salas" help="Entrar numa sala continua liberado para todos">
            <Segmented
              label="Quem cria salas"
              value={draft.roomCreation}
              options={ROOM_CREATION_OPTIONS}
              disabled={pending}
              onChange={(roomCreation) => change({ roomCreation })}
            />
          </SettingRow>
          {numberRow(
            'roomsPerAccount',
            `Quantas cada pessoa pode ter como dona, ${range(SETTINGS_LIMITS.roomsPerAccount)}`,
          )}
          {numberRow(
            'defaultMaxMembers',
            `O valor sugerido numa sala nova; o dono muda ${range(SETTINGS_LIMITS.defaultMaxMembers)}`,
          )}
        </SettingList>
        <SettingList title="Discord">
          {numberRow(
            'accountMaxLeases',
            `Quantos usam o túnel do Discord ao mesmo tempo, ${range(SETTINGS_LIMITS.accountMaxLeases)}`,
          )}
        </SettingList>
      </div>
      {/* Always here, so a screen reader announces the notice when it shows up. Below the fields,
          which would otherwise move under the pointer on the first click of a stepper. */}
      <div
        aria-live="polite"
        className="sticky bottom-4 z-10 max-h-[50svh] overflow-y-auto rounded-xl bg-background not-empty:mt-6"
      >
        {changes.length > 0 || invalid.length > 0 ? (
          <UnsavedNotice
            changes={changes}
            invalid={invalid.map((setting) => `${NUMBER_LABEL[setting]}: ${errors[setting]}`)}
            pending={pending}
            onDiscard={discard}
          />
        ) : null}
      </div>
    </form>
  )
}

function UnsavedNotice({
  changes,
  invalid,
  pending,
  onDiscard,
}: {
  changes: SettingsChange[]
  invalid: string[]
  pending: boolean
  onDiscard: () => void
}) {
  const lines = [...invalid.map((title) => ({ title, effect: '' })), ...changes]
  const [only] = lines
  const title =
    invalid.length > 0
      ? 'Corrija para salvar'
      : lines.length === 1
        ? only.title
        : `${lines.length} mudanças para salvar`
  const applies = invalid.length > 0 ? null : 'Vale assim que salvar.'

  return (
    <Notice
      tone={invalid.length > 0 ? 'error' : 'warning'}
      title={title}
      action={
        <div className="ml-auto flex items-center gap-2">
          <Button type="button" variant="ghost" disabled={pending} onClick={onDiscard}>
            Descartar
          </Button>
          <Button type="submit" disabled={pending || invalid.length > 0}>
            {pending ? 'Salvando…' : 'Salvar'}
          </Button>
        </div>
      }
    >
      {lines.length === 1 && applies ? (
        `${only.effect} ${applies}`
      ) : (
        <>
          <ul className="flex flex-col gap-1.5">
            {lines.map((line) => (
              <li key={line.title}>
                <span className="text-foreground">{line.title}</span>
                {line.effect ? <p>{line.effect}</p> : null}
              </li>
            ))}
          </ul>
          {applies ? <p className="mt-1.5">{applies}</p> : null}
        </>
      )}
    </Notice>
  )
}
