import { describe, expect, it } from 'vitest'
import { countOnline, MEMBER_STATUS_LABEL, memberStatus } from './member-status'

const online = { online: true, switched_off: false }
const switchedOff = { online: false, switched_off: true }
const offline = { online: false, switched_off: false }

describe('memberStatus', () => {
  it('tells who turned the room off from who has no connection', () => {
    expect(memberStatus(online)).toBe('online')
    expect(memberStatus(switchedOff)).toBe('switched_off')
    expect(memberStatus(offline)).toBe('offline')
  })

  it('names each status in words, not only by color', () => {
    const labels = [online, switchedOff, offline].map((m) => MEMBER_STATUS_LABEL[memberStatus(m)])
    expect(labels).toEqual(['online', 'desligado', 'offline'])
  })
})

describe('countOnline', () => {
  it('leaves out who turned the room off', () => {
    const members = [online, switchedOff, offline, online].map((m) => ({ status: memberStatus(m) }))
    expect(countOnline(members)).toBe(2)
  })
})
