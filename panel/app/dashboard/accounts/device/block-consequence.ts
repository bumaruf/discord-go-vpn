import type { ListedDevice } from '@/lib/listed-devices'

/** The server doesn't say which of the account's devices holds its room connection. */
export function blockConsequence({
  device,
  roomsOnline,
  onlyDevice,
}: {
  device: ListedDevice
  roomsOnline: boolean
  onlyDevice: boolean
}): string {
  const falls = device.peer?.online
    ? 'O túnel do Discord e a conexão das salas dele caem na hora, e as próximas são recusadas'
    : roomsOnline
      ? 'Se for ele que está nas salas, a conexão cai na hora, e as próximas são recusadas'
      : 'As próximas conexões dele são recusadas'
  const stays = onlyDevice
    ? 'É o único dispositivo da conta.'
    : 'A conta e os outros dispositivos continuam funcionando.'
  return `${falls} até você desbloquear. ${stays}`
}
