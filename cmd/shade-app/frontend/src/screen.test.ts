import { describe, expect, it } from 'vitest'
import { restoredScreen, sectionOf } from './screen'

describe('restoredScreen', () => {
  it('brings back the screen the window showed before reopening', () => {
    expect(restoredScreen('{"name":"settings"}')).toEqual({ name: 'settings' })
    expect(restoredScreen('{"name":"room","id":"r1"}')).toEqual({ name: 'room', id: 'r1' })
    expect(restoredScreen('{"name":"new","mode":"create"}')).toEqual({ name: 'new', mode: 'create' })
  })

  it('leaves out a room link, which the reopen does not bring', () => {
    expect(restoredScreen('{"name":"new","mode":"join","link":{"kind":"room","code":"K7Q4MX"}}')).toEqual({
      name: 'new',
      mode: 'join',
    })
  })

  it('starts on the home screen when there is nothing to bring back', () => {
    for (const saved of ['', 'not json', 'null', '{"name":"room"}', '{"name":"new","mode":"x"}', '{"name":"gone"}'])
      expect(restoredScreen(saved)).toEqual({ name: 'home' })
  })
})

describe('sectionOf', () => {
  // As a window reopening in this version finds them, the older versions' names included.
  it.each([
    ['{"name":"home"}', 'home'],
    ['{"name":"rooms"}', 'rooms'],
    ['{"name":"room","id":"r1"}', 'rooms'],
    ['{"name":"new","mode":"create"}', 'rooms'],
    ['{"name":"new","mode":"join"}', 'rooms'],
    ['{"name":"transfers"}', 'transfers'],
    ['{"name":"gone"}', 'home'],
  ])('lights the tab of %s', (saved, section) => {
    expect(sectionOf(restoredScreen(saved))).toBe(section)
  })

  it('lights no tab on the settings, which the account menu opens', () => {
    expect(sectionOf(restoredScreen('{"name":"settings"}'))).toBeNull()
  })
})
