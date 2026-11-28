import { describe, expect, it } from 'vitest'
import { scheduleIntervalLabel } from './scheduleDisplay'

describe('scheduleIntervalLabel', () => {
  it('shows only the portion of a cross-midnight event relevant to the selected day', () => {
    const start = '2026-11-28T20:30:00Z'
    const end = '2026-11-29T01:00:00Z'
    expect(scheduleIntervalLabel(start, end, '2026-11-28', 'Europe/Moscow')).toBe('с 23:30')
    expect(scheduleIntervalLabel(start, end, '2026-11-29', 'Europe/Moscow')).toBe('до 04:00')
  })

  it('shows both times for an interval on one local date', () => {
    expect(scheduleIntervalLabel('2026-11-28T07:00:00Z', '2026-11-28T08:00:00Z', '2026-11-28', 'Europe/Moscow'))
      .toBe('10:00–11:00')
  })
})
