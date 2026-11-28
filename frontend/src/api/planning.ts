import type { DateStr } from './types'
import type { TaskTimingApi } from './taskTiming'

type Interval = { id: string; start: string; end: string }
export type FixedEventInput = { title: string; start: string; end: string }
export type FixedEvent = FixedEventInput & { id: string; revision: string }

export type ScheduleBlock =
  | (Interval & { kind: 'task'; task_id: number; title: string; pinned: boolean; estimated: boolean; done: boolean })
  | (FixedEvent & { kind: 'event' })
  | (Interval & { kind: 'free' })

export type Schedule = {
  date: DateStr
  zone: string
  revision: string
  blocks: ScheduleBlock[]
  untimed_task_ids: number[]
  task_minutes: number
  capacity_minutes: number
  warnings: string[]
}

export type Preview = Pick<Schedule, 'blocks' | 'task_minutes' | 'capacity_minutes' | 'warnings'> & {
  id: string
  base_revision: string
  expires_at: string
  reasons: { task_id: number; code: string; had_slot?: boolean }[]
  unplaced: { task_id: number; code: string; title?: string; had_slot?: boolean }[]
}

export type PlanEdit =
  | { task_id: number; action: 'exclude' }
  | { task_id: number; action: 'place'; start: string; pinned: boolean }

export interface ScheduleApi {
  schedule(date: DateStr): Promise<Schedule>
  createEvent(input: FixedEventInput, idempotencyKey: string): Promise<FixedEvent>
  updateEvent(id: string, input: Partial<FixedEventInput> & { revision: string }): Promise<FixedEvent>
  removeEvent(id: string, revision: string): Promise<void>
}

export interface PlanningApi extends TaskTimingApi, ScheduleApi {
  preview(input: { date: DateStr; mode: 'full' | 'remaining' }): Promise<Preview>
  confirm(
    input: { preview_id: string; base_revision: string; edits: PlanEdit[] },
    idempotencyKey: string,
  ): Promise<Schedule>
}
