import { describe, expect, it } from 'vitest'
import { createTaskTimingMock } from './taskTimingMock'

describe('task timing demo adapter', () => {
  it('starts with optional timing fields empty and preserves the supplied date', async () => {
    const api = createTaskTimingMock(14, '2026-11-28')
    expect(await api.taskTiming(14)).toMatchObject({
      scheduled_for: '2026-11-28', starts_at: null, duration_minutes: null, pinned: false,
    })
    await expect(api.taskTiming(15)).rejects.toMatchObject({ status: 404 })
  })

  it('applies partial edits, rejects a stale revision and accepts explicit clears', async () => {
    const api = createTaskTimingMock(14, null)
    const original = await api.taskTiming(14)
    const saved = await api.saveTaskTiming(14, {
      revision: original.revision, duration_minutes: 45, exclude_from_auto_plan: true,
    })
    expect(saved).toMatchObject({ duration_minutes: 45, exclude_from_auto_plan: true, scheduled_for: null })
    await expect(api.saveTaskTiming(14, { revision: original.revision, duration_minutes: 90 }))
      .rejects.toMatchObject({ status: 409 })
    expect(await api.taskTiming(14)).toEqual(saved)
    expect(await api.saveTaskTiming(14, { revision: saved.revision, duration_minutes: null }))
      .toMatchObject({ duration_minutes: null, exclude_from_auto_plan: true })
  })
})
