import { SETTINGS_LIMITS, type ServerSettings } from '@/lib/settings-limits'

export type NumberSetting = keyof typeof SETTINGS_LIMITS

/** The page's fields; the numbers stay as typed, which may not be a number yet. */
export type SettingsDraft = Record<NumberSetting, string> &
  Record<'roomCreation', ServerSettings['room_creation']>

export const ROOM_CREATION_LABEL: Record<ServerSettings['room_creation'], string> = {
  everyone: 'Qualquer conta',
  admins: 'Só administradores',
}

export const NUMBER_LABEL: Record<NumberSetting, string> = {
  roomsPerAccount: 'Salas por conta',
  defaultMaxMembers: 'Pessoas por sala',
  accountMaxLeases: 'Dispositivos por conta',
}

export interface SettingsChange {
  title: string
  effect: string
}

interface Limits {
  min: number
  max: number
}

export function draftOf(settings: ServerSettings): SettingsDraft {
  return {
    roomCreation: settings.room_creation,
    roomsPerAccount: String(settings.rooms_per_account),
    defaultMaxMembers: String(settings.default_max_members),
    accountMaxLeases: String(settings.account_max_leases),
  }
}

function parseNumber(draft: SettingsDraft, setting: NumberSetting): number | null {
  const { min, max } = SETTINGS_LIMITS[setting]
  const typed = draft[setting].trim()
  const n = Number(typed)
  return /^\d+$/.test(typed) && n >= min && n <= max ? n : null
}

/** What to save, or `null` while something is invalid. */
export function parseDraft(draft: SettingsDraft): ServerSettings | null {
  const roomsPerAccount = parseNumber(draft, 'roomsPerAccount')
  const defaultMaxMembers = parseNumber(draft, 'defaultMaxMembers')
  const accountMaxLeases = parseNumber(draft, 'accountMaxLeases')
  if (
    !Object.hasOwn(ROOM_CREATION_LABEL, draft.roomCreation) ||
    roomsPerAccount === null ||
    defaultMaxMembers === null ||
    accountMaxLeases === null
  ) {
    return null
  }
  return {
    room_creation: draft.roomCreation,
    rooms_per_account: roomsPerAccount,
    default_max_members: defaultMaxMembers,
    account_max_leases: accountMaxLeases,
  }
}

export function draftErrors(draft: SettingsDraft): Partial<Record<NumberSetting, string>> {
  const errors: Partial<Record<NumberSetting, string>> = {}
  for (const setting of Object.keys(NUMBER_LABEL) as NumberSetting[]) {
    const { min, max } = SETTINGS_LIMITS[setting]
    if (parseNumber(draft, setting) === null) {
      errors[setting] = `Use um número inteiro de ${min} a ${max}.`
    }
  }
  return errors
}

// What each change does on the server: Create and Transfer in internal/provisiond/rooms, and
// reserveAddress in internal/provisiond/lease.
const NUMBER_EFFECT: Record<NumberSetting, (from: number, to: number) => string> = {
  roomsPerAccount: (from, to) =>
    to < from
      ? `Quem já tem ${to} ou mais fica com as que tem e só não cria nem recebe outras.`
      : `Quem tinha chegado a ${from} já pode criar ou receber outras.`,
  defaultMaxMembers: () =>
    'Só nas salas novas criadas no padrão. As que existem ficam com o limite que têm.',
  accountMaxLeases: (from, to) =>
    to < from
      ? 'Ninguém cai agora. O limite vale quando um dispositivo conecta ou reconecta.'
      : `Quem estava no limite de ${from} já pode conectar outro dispositivo.`,
}

const ROOM_CREATION_EFFECT: Record<ServerSettings['room_creation'], string> = {
  everyone: 'Qualquer conta volta a criar salas, até o limite de salas por conta.',
  admins: 'As salas que existem continuam, com os mesmos donos.',
}

/** What saving would change, in the order of the page. An invalid number changes nothing yet. */
export function settingsChanges(saved: ServerSettings, draft: SettingsDraft): SettingsChange[] {
  const before = draftOf(saved)
  const changes: SettingsChange[] = []

  if (draft.roomCreation !== before.roomCreation) {
    const from = ROOM_CREATION_LABEL[before.roomCreation]
    const to = ROOM_CREATION_LABEL[draft.roomCreation]
    changes.push({
      title: `Quem cria salas: de ${from} para ${to}`,
      effect: ROOM_CREATION_EFFECT[draft.roomCreation],
    })
  }
  for (const setting of Object.keys(NUMBER_LABEL) as NumberSetting[]) {
    const from = Number(before[setting])
    const to = parseNumber(draft, setting)
    if (to === null || to === from) continue
    changes.push({
      title: `${NUMBER_LABEL[setting]}: de ${from} para ${to}`,
      effect: NUMBER_EFFECT[setting](from, to),
    })
  }
  return changes
}

/** The minus and plus buttons; an invalid number comes back to the range. */
export function stepped(typed: string, by: 1 | -1, { min, max }: Limits): string {
  const n = Number.parseInt(typed, 10)
  if (Number.isNaN(n)) return String(min)
  return String(Math.min(max, Math.max(min, n + by)))
}
