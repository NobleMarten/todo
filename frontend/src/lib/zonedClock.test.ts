import { describe, expect, it } from 'vitest'
import { clockInZone, startsInZone } from './zonedClock'

describe('zoned task clock', () => {
  it('uses the settings zone independently of the device zone', () => {
    expect(startsInZone('2026-11-28', '10:15', 'Europe/Moscow')).toEqual(['2026-11-28T10:15:00+03:00'])
    expect(clockInZone('2026-11-28T07:15:00Z', 'Europe/Moscow')).toBe('10:15')
    expect(startsInZone('2026-11-28', '00:00', 'Asia/Kathmandu')).toEqual(['2026-11-28T00:00:00+05:45'])
  })

  it('rejects a spring gap and offers both offsets for the repeated hour', () => {
    expect(startsInZone('2026-03-29', '02:30', 'Europe/Berlin')).toEqual([])
    expect(startsInZone('2026-10-25', '02:30', 'Europe/Berlin')).toEqual([
      '2026-10-25T02:30:00+02:00',
      '2026-10-25T02:30:00+01:00',
    ])
  })
})
