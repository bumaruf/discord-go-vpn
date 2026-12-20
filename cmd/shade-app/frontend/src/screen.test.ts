import { describe, expect, it } from 'vitest'
import { restoredScreen } from './screen'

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
