import { ApiError } from './client'
import { planningSettingsApi } from './planningSettings'
import { getTask, patchTask } from './tasks'
import type { DateStr, Task } from './types'
import { cache } from '../lib/cache'
import { notifyChanged } from '../lib/sync'

export type TaskTiming = {
  revision: string
  scheduled_for: DateStr | null
  starts_at: string | null
  duration_minutes: number | null
  pinned: boolean
  exclude_from_auto_plan: boolean
}

export type TaskTimingPatch = Pick<TaskTiming, 'revision'> & Partial<Omit<TaskTiming, 'revision'>>

export interface TaskTimingApi {
  taskTiming(taskId: number): Promise<TaskTiming>
  saveTaskTiming(taskId: number, patch: TaskTimingPatch): Promise<TaskTiming>
  zone?(): Promise<string>
}

function timingOf(task: Task): TaskTiming {
  if (typeof task.revision !== 'string') {
    throw new ApiError(404, 'TIMING_UNAVAILABLE', 'task timing is unavailable')
  }
  return {
    revision: task.revision, scheduled_for: task.scheduled_for,
    starts_at: task.starts_at ?? null, duration_minutes: task.duration_minutes ?? null,
    pinned: task.pinned ?? false, exclude_from_auto_plan: task.exclude_from_auto_plan ?? false,
  }
}

export const taskTimingApi: TaskTimingApi = {
  taskTiming: async (id) => timingOf(await getTask(id)),
  zone: async () => (await planningSettingsApi.settings()).zone,
  async saveTaskTiming(id, patch) {
    const task = await patchTask(id, patch)
    const timing = timingOf(task)
    cache.patchTask(task)
    notifyChanged()
    return timing
  },
}
