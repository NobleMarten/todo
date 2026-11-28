import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Preview } from './planning'
import { plannerApi } from './planner'

afterEach(() => vi.unstubAllGlobals())

describe('planner API', () => {
  it('gets a preview, confirms edits with the same key and loads the day review', async () => {
    const preview: Preview = {
      id: 'signed-token', base_revision: 'snapshot', expires_at: '2026-11-29T09:15:00Z',
      blocks: [], reasons: [], unplaced: [], task_minutes: 0, capacity_minutes: 300, warnings: [],
    }
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(Response.json(preview))
      .mockResolvedValueOnce(Response.json({ revision: 'new' }))
      .mockResolvedValueOnce(Response.json({ date: '2026-11-29', done_ids: [], unfinished_ids: [7] }))
    vi.stubGlobal('fetch', fetch)

    await expect(plannerApi.preview('2026-11-29', 'remaining')).resolves.toEqual(preview)
    await plannerApi.confirm(preview, [{ task_id: 7, action: 'exclude' }], 'confirm-07')
    await expect(plannerApi.review('2026-11-29')).resolves.toMatchObject({ unfinished_ids: [7] })
    expect(fetch).toHaveBeenNthCalledWith(1, '/day/schedule/preview', expect.objectContaining({
      method: 'POST', body: '{"date":"2026-11-29","mode":"remaining"}',
    }))
    expect(fetch).toHaveBeenNthCalledWith(2, '/day/schedule/confirm', expect.objectContaining({
      method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': 'confirm-07' },
      body: '{"preview_id":"signed-token","base_revision":"snapshot","edits":[{"task_id":7,"action":"exclude"}]}',
    }))
    expect(fetch).toHaveBeenNthCalledWith(3, '/day/review?date=2026-11-29', expect.objectContaining({ method: 'GET' }))
  })
})
