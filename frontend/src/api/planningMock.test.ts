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

describe('fixed events in the planning demo', () => {
  const input = { title: 'Встреча', start: `${date}T16:00:00+03:00`, end: `${date}T17:00:00+03:00` }

  it('replays creation, lists the event and rejects reuse of the key with a different payload', async () => {
    const api = createPlanningMock(date)
    const created = await api.createEvent(input, 'create-1')
    expect(await api.createEvent(input, 'create-1')).toEqual(created)
    expect((await api.schedule(date)).blocks.filter((block) => block.id === created.id))
      .toEqual([{ ...created, kind: 'event' }])
    await expect(api.createEvent({ ...input, title: 'Другая' }, 'create-1')).rejects.toMatchObject({ status: 409 })
  })

  it('checks revisions and invalidates a preview after a fixed event is changed', async () => {
    const api = createPlanningMock(date)
    const event = await api.createEvent(input, 'create-1')
    const preview = await api.preview({ date, mode: 'full' })
    const updated = await api.updateEvent(event.id, { revision: event.revision, title: 'Разбор' })
    await expect(api.removeEvent(event.id, event.revision)).rejects.toMatchObject({ status: 409 })
    await expect(api.confirm({ preview_id: preview.id, base_revision: preview.base_revision, edits: [] }, 'confirm-1'))
      .rejects.toThrow('План изменился')
    await api.removeEvent(event.id, updated.revision)
    expect((await api.schedule(date)).blocks.some((block) => block.id === event.id)).toBe(false)
  })
})
