import { createTaskTimingMock } from './taskTimingMock'
import type { DateStr } from './types'
import type { PlanningApi, Preview, Schedule } from './planning'

/** Fixtures для review интерфейса. Время и блоки заданы вручную. */
export function createPlanningMock(date: DateStr): PlanningApi {
  const time = (clock: string) => `${date}T${clock}:00+03:00`
  const event = { id: 'event', kind: 'event', title: 'Лекция', start: time('10:00'), end: time('11:30') } as const
  const task = {
    id: 'task', kind: 'task', task_id: 1001, title: 'Разобрать конспект',
    pinned: false, start: time('11:30'), end: time('12:15'),
  } as const
  const placements = new Map([
    [task.start, task.end],
    [time('12:15'), time('13:00')],
  ])
  let saved: Schedule = {
    date, zone: 'Europe/Moscow', revision: 'draft-r1', task_minutes: 0, capacity_minutes: 180,
    blocks: [event, { id: 'free', kind: 'free', start: time('11:30'), end: time('12:15') }],
    untimed_task_ids: [1001, 1002], warnings: [],
  }
  let proposal: Preview | undefined
  const confirmations = new Map<string, { request: string; result: Schedule }>()

  return {
    ...createTaskTimingMock(task.task_id, date),
    async schedule() {
      return structuredClone(saved)
    },
    async preview({ mode }) {
      const proposedTask = saved.blocks.find((block) => block.kind === 'task' && block.pinned) ?? task
      proposal = {
        id: `draft-${mode}-${saved.revision}`,
        base_revision: saved.revision,
        expires_at: time('23:59'),
        blocks: mode === 'remaining' ? [proposedTask] : [event, proposedTask],
        reasons: [{ task_id: 1001, code: 'UPCOMING_DEADLINE' }],
        unplaced: [{ task_id: 1002, code: 'NO_CAPACITY' }],
        task_minutes: 45, capacity_minutes: 180, warnings: [],
      }
      return structuredClone(proposal)
    },
    async confirm(input, key) {
      const request = JSON.stringify(input)
      const previous = confirmations.get(key)
      if (previous) {
        if (previous.request !== request) throw new Error('Запрос с этим ключом уже использован')
        return structuredClone(previous.result)
      }
      if (!proposal || input.preview_id !== proposal.id || input.base_revision !== saved.revision) {
        throw new Error('План изменился. Составьте новое предложение.')
      }
      const edit = input.edits.find((item) => item.task_id === task.task_id)
      const proposedTask = proposal.blocks.find((block) => block.kind === 'task') ?? task
      const included = edit?.action !== 'exclude'
      const start = edit?.action === 'place' ? edit.start : proposedTask.start
      const end = placements.get(start)
      if (!end) throw new Error('Выбранное время конфликтует с фиксированным событием')
      saved = {
        ...saved,
        revision: `${saved.revision}-confirmed`,
        blocks: included ? [event, {
          ...proposedTask,
          start,
          end,
          pinned: edit?.action === 'place' ? edit.pinned : proposedTask.pinned,
        }] : [event],
        untimed_task_ids: included ? [1002] : [1001, 1002],
        task_minutes: included ? 45 : 0,
      }
      confirmations.set(key, { request, result: saved })
      return structuredClone(saved)
    },
  }
}
