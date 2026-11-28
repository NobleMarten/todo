import { ApiError } from './client'
import type { TaskTiming, TaskTimingApi } from './taskTiming'
import type { DateStr } from './types'

export function createTaskTimingMock(id: number, date: DateStr | null): TaskTimingApi {
  let timing: TaskTiming = {
    revision: 'timing-r1',
    scheduled_for: date,
    starts_at: null,
    duration_minutes: null,
    pinned: false,
    exclude_from_auto_plan: false,
  }

  const requireTask = (taskId: number) => {
    if (taskId !== id) throw new ApiError(404, 'TASK_NOT_FOUND', 'test task not found')
  }

  return {
    async taskTiming(taskId) {
      requireTask(taskId)
      return { ...timing }
    },
    async saveTaskTiming(taskId, patch) {
      requireTask(taskId)
      if (patch.revision !== timing.revision) {
        throw new ApiError(409, 'CONFLICT', 'task timing revision is stale')
      }
      timing = { ...timing, ...patch, revision: `${timing.revision}-saved` }
      return { ...timing }
    },
  }
}
