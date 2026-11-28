import { describe, expect, it } from 'vitest'
import { createPlanningMock } from './planningMock'

const date = '2026-11-27'

describe('planning demo', () => {
  it('keeps generating a preview separate from saving it', async () => {
    const api = createPlanningMock(date)
    const before = await api.schedule(date)
    const preview = await api.preview({ date, mode: 'full' })

    expect(preview.blocks.some((block) => block.kind === 'task')).toBe(true)
    expect(preview.unplaced).toEqual([{ task_id: 1002, code: 'NO_CAPACITY' }])
    expect(await api.schedule(date)).toEqual(before)
  })

  it('preserves the fixed event, replays a confirmation and rejects a stale proposal', async () => {
    const api = createPlanningMock(date)
    const preview = await api.preview({ date, mode: 'remaining' })
    const request = {
      preview_id: preview.id,
      base_revision: preview.base_revision,
      edits: [{ task_id: 1001, action: 'exclude' as const }],
    }
    const saved = await api.confirm(request, 'confirm-1')

    expect(saved.blocks.map((block) => block.kind)).toEqual(['event'])
    expect(saved.untimed_task_ids).toEqual([1001, 1002])
    expect(await api.confirm(request, 'confirm-1')).toEqual(saved)
    await expect(api.confirm(request, 'confirm-2')).rejects.toThrow('План изменился')
  })

  it('leaves the confirmed schedule untouched when a fixture placement conflicts', async () => {
    const api = createPlanningMock(date)
    const before = await api.schedule(date)
    const preview = await api.preview({ date, mode: 'full' })
    const draft = {
      preview_id: preview.id,
      base_revision: preview.base_revision,
      edits: [{ task_id: 1001, action: 'place' as const, start: `${date}T10:30:00+03:00`, pinned: true }],
    }
    await expect(api.confirm(draft, 'conflict')).rejects.toThrow('конфликтует')
    expect(await api.schedule(date)).toEqual(before)

    const start = `${date}T12:15:00+03:00`
    const saved = await api.confirm({ ...draft, edits: [{ ...draft.edits[0], start }] }, 'valid')
    expect(saved.blocks.find((block) => block.kind === 'task')).toMatchObject({ start, pinned: true })

    const remaining = await api.preview({ date, mode: 'remaining' })
    const replanned = await api.confirm({
      preview_id: remaining.id, base_revision: remaining.base_revision, edits: [],
    }, 'remaining')
    expect(replanned.blocks).toEqual(saved.blocks)
  })
})
