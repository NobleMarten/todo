import { afterEach, describe, expect, it, vi } from 'vitest'
import { planningSettingsApi } from './planningSettings'

afterEach(() => vi.unstubAllGlobals())

const settings = {
  revision: '0', zone: 'Europe/Moscow', windows: [],
  default_minutes: 30, max_task_minutes: 300, break_minutes: 10, reserve_minutes: 40,
}

describe('planningSettingsApi', () => {
  it('loads and saves through the same-origin settings endpoint', async () => {
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(Response.json(settings))
      .mockResolvedValueOnce(Response.json({ ...settings, revision: '1', break_minutes: 0 }))
    vi.stubGlobal('fetch', fetch)

    await expect(planningSettingsApi.settings()).resolves.toEqual(settings)
    await expect(planningSettingsApi.saveSettings({ revision: '0', break_minutes: 0 }))
      .resolves.toMatchObject({ revision: '1', break_minutes: 0 })

    expect(fetch).toHaveBeenNthCalledWith(1, '/day/settings', expect.objectContaining({ method: 'GET' }))
    expect(fetch).toHaveBeenNthCalledWith(2, '/day/settings', expect.objectContaining({
      method: 'PATCH', body: '{"revision":"0","break_minutes":0}',
    }))
  })

  it('propagates a conflict without writing another request', async () => {
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(Response.json({ code: 'CONFLICT' }, { status: 409 }))
    vi.stubGlobal('fetch', fetch)

    await expect(planningSettingsApi.saveSettings({ revision: '0', windows: [] }))
      .rejects.toMatchObject({ status: 409, code: 'CONFLICT' })
    expect(fetch).toHaveBeenCalledTimes(1)
  })
})
