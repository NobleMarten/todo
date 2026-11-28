import { afterEach, describe, expect, it, vi } from 'vitest'
import { scheduleApi } from './schedule'

afterEach(() => vi.unstubAllGlobals())

describe('schedule API', () => {
  it('uses same-origin routes and sends the creation key and quoted event revision', async () => {
    const fetch = vi.fn<typeof globalThis.fetch>()
      .mockResolvedValueOnce(Response.json({ date: '2026-11-28' }))
      .mockResolvedValueOnce(Response.json({ id: '42', revision: '1' }, { status: 201 }))
      .mockResolvedValueOnce(Response.json({ id: '42', revision: '2' }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetch)
    const event = { title: 'Встреча', start: '2026-11-28T07:00:00Z', end: '2026-11-28T08:00:00Z' }
    await scheduleApi.schedule('2026-11-28')
    await scheduleApi.createEvent(event, 'key')
    await scheduleApi.updateEvent('42', { title: 'Разбор', revision: '1' })
    await scheduleApi.removeEvent('42', '2')
    expect(fetch).toHaveBeenNthCalledWith(1, '/day/schedule?date=2026-11-28', expect.objectContaining({ method: 'GET' }))
    expect(fetch).toHaveBeenNthCalledWith(2, '/day/events', expect.objectContaining({
      method: 'POST', headers: { 'Content-Type': 'application/json', 'Idempotency-Key': 'key' }, body: JSON.stringify(event),
    }))
    expect(fetch).toHaveBeenNthCalledWith(3, '/day/events/42', expect.objectContaining({
      method: 'PATCH', body: '{"title":"Разбор","revision":"1"}',
    }))
    expect(fetch).toHaveBeenNthCalledWith(4, '/day/events/42', expect.objectContaining({
      method: 'DELETE', headers: { 'If-Match': '"2"' },
    }))
  })
})
