import { expect, it } from 'vitest'
import { accountView, joinedRoom, listedDevice, onlinePeer } from '../fake-account'
import { suspensionEffects } from './suspension-effects'

const texts = (change: Parameters<typeof accountView>[0]) =>
  suspensionEffects(accountView(change)).map((effect) => effect.text)

const leasing = (name: string, online = true) =>
  listedDevice(name, { peer: { ...onlinePeer(), online } })

it('names the tunnel and the room that drop now', () => {
  expect(
    texts({
      devices: [leasing('caio-pc'), listedDevice('off')],
      roomsOnline: true,
      rooms: [joinedRoom('Sexta do Valheim', true), joinedRoom('CS de domingo', false)],
    }),
  ).toEqual([
    'Cai 1 túnel do Discord, em caio-pc',
    'Cai a conexão com a sala Sexta do Valheim',
    'Sai do app em todos os dispositivos',
  ])
})

it('names all of them when there are several, silent leases too', () => {
  expect(
    texts({
      devices: [leasing('caio-pc'), leasing(''), leasing('note', false)],
      roomsOnline: true,
      rooms: [joinedRoom('Valheim', true), joinedRoom('CS', true)],
    }),
  ).toEqual([
    'Caem 3 túneis do Discord, em caio-pc, sem nome e note',
    'Cai a conexão com as salas Valheim e CS',
    'Sai do app em todos os dispositivos',
  ])
})

it('still tells of a room connection with every room off, or unknown', () => {
  expect(texts({ roomsOnline: true })).toEqual([
    'Cai a conexão com as salas',
    'Sai do app em todos os dispositivos',
  ])
})

it('only signs out an account that is not connected', () => {
  expect(texts({ rooms: [joinedRoom('CS', false)] })).toEqual([
    'Sai do app em todos os dispositivos',
  ])
})
