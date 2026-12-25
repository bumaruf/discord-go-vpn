import { expect, it } from 'vitest'
import { listedDevice, onlinePeer } from '../fake-account'
import { blockConsequence } from './block-consequence'

const onTunnel = listedDevice('pc', { peer: onlinePeer() })
const off = listedDevice('note')

it.each([
  [
    'on the tunnel, among others',
    { device: onTunnel, roomsOnline: true, onlyDevice: false },
    'O túnel do Discord dele cai na hora, e a conexão das salas também, se for dele; as próximas conexões são recusadas até você desbloquear. A conta e os outros dispositivos continuam funcionando.',
  ],
  [
    'leasing, in an account with the rooms off',
    { device: onTunnel, roomsOnline: false, onlyDevice: true },
    'O túnel do Discord dele cai na hora, e as próximas conexões são recusadas até você desbloquear. É o único dispositivo da conta.',
  ],
  [
    'off, in an account that is in the rooms from some device',
    { device: off, roomsOnline: true, onlyDevice: false },
    'Se for ele que está nas salas, a conexão cai na hora, e as próximas conexões são recusadas até você desbloquear. A conta e os outros dispositivos continuam funcionando.',
  ],
  [
    'off, the only one of the account',
    { device: off, roomsOnline: false, onlyDevice: true },
    'As próximas conexões dele são recusadas até você desbloquear. É o único dispositivo da conta.',
  ],
])('says what blocking takes down: %s', (_, situation, text) => {
  expect(blockConsequence(situation)).toBe(text)
})
