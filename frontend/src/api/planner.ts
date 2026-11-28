import { request } from './client'
import type { PlanEdit, Preview, Schedule } from './planning'
import type { DateStr } from './types'

export type PlanMode = 'full' | 'remaining'

export const plannerApi = {
  preview: (date: DateStr, mode: PlanMode) =>
    request<Preview>('POST', '/day/schedule/preview', { body: { date, mode } }),
  confirm: (preview: Preview, edits: PlanEdit[], key: string) =>
    request<Schedule>('POST', '/day/schedule/confirm', {
      body: { preview_id: preview.id, base_revision: preview.base_revision, edits },
      headers: { 'Idempotency-Key': key },
    }),
  review: (date: DateStr) =>
    request<{ date: DateStr; done_ids: number[]; unfinished_ids: number[] }>('GET', '/day/review', { query: { date } }),
}
