import 'server-only'

import { actOnProvisiond, readProvisiond } from './provisiond'

import type { ServerSettings } from './settings-limits'

export { SETTINGS_LIMITS, type ServerSettings } from './settings-limits'

export function readSettings(): Promise<ServerSettings> {
  return readProvisiond<ServerSettings>('/admin/settings')
}

export function saveSettings(settings: ServerSettings) {
  return actOnProvisiond('PUT', '/admin/settings', settings)
}
