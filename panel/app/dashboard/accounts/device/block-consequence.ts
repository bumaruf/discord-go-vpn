import type { ListedDevice } from '@/lib/listed-devices'

/** The panel doesn't know which of the account's devices holds its room connection. */
export function blockConsequence({
  device,
  roomsOnline,
  onlyDevice,
}: {
  device: ListedDevice
  roomsOnline: boolean
  onlyDevice: boolean
}): string {
  const stays = onlyDevice
    ? 'É o único dispositivo da conta.'
    : 'A conta e os outros dispositivos continuam funcionando.'
  return `${falls(device.peer !== undefined, roomsOnline)} até você desbloquear. ${stays}`
}

function falls(leasing: boolean, roomsOnline: boolean): string {
  const refused = 'as próximas conexões são recusadas'
  if (leasing && roomsOnline) {
    return `O túnel do Discord dele cai na hora, e a conexão das salas também, se for dele; ${refused}`
  }
  if (leasing) return `O túnel do Discord dele cai na hora, e ${refused}`
  if (roomsOnline) return `Se for ele que está nas salas, a conexão cai na hora, e ${refused}`
  return 'As próximas conexões dele são recusadas'
}
