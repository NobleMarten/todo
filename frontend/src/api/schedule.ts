import { request } from './client'
import type { FixedEvent, Schedule, ScheduleApi } from './planning'

export const scheduleApi: ScheduleApi = {
  schedule: (date) => request<Schedule>('GET', '/day/schedule', { query: { date } }),
  createEvent: (body, key) => request<FixedEvent>('POST', '/day/events', {
    body, headers: { 'Idempotency-Key': key },
  }),
  updateEvent: (id, body) => request<FixedEvent>('PATCH', `/day/events/${encodeURIComponent(id)}`, { body }),
  removeEvent: (id, revision) => request<void>('DELETE', `/day/events/${encodeURIComponent(id)}`, {
    headers: { 'If-Match': JSON.stringify(revision) },
  }),
}
