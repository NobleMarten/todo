import { ApiError } from './client'
import { createTaskTimingMock } from './taskTimingMock'
import type { DateStr } from './types'
import type { FixedEvent, PlanningApi, Preview, Schedule } from './planning'

/** Fixtures для review интерфейса. Время и блоки заданы вручную. */
export function createPlanningMock(date: DateStr): PlanningApi {
  const time = (clock: string) => `${date}T${clock}:00+03:00`
  const event = { id: 'event', kind: 'event', revision: 'e1', title: 'Лекция', start: time('10:00'), end: time('11:30') } as const
  const events = new Map<string, FixedEvent>([[event.id, event]])
  const creations = new Map<string, { request: string; result: FixedEvent }>()
  let eventCounter = 1
  const task = {
    id: 'task', kind: 'task', task_id: 1001, title: 'Разобрать конспект',
    pinned: false, estimated: false, done: false, start: time('11:30'), end: time('12:15'),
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

  const dayStart = Date.parse(time('00:00'))
  const dayEnd = dayStart + 24 * 60 * 60 * 1000
  const visibleEvents = () => [...events.values()]
    .filter(({ start, end }) => Date.parse(start) < dayEnd && Date.parse(end) > dayStart)
    .map((item) => ({ ...item, kind: 'event' as const }))
  const sortByStart = (a: { start: string }, b: { start: string }) => Date.parse(a.start) - Date.parse(b.start)
  const eventsChanged = () => {
    saved = {
      ...saved,
      revision: `${saved.revision}-events`,
      // The original free interval is a fixture; it cannot be recalculated by this adapter.
      blocks: [...saved.blocks.filter((block) => block.kind === 'task'), ...visibleEvents()].sort(sortByStart),
    }
  }

  const requireEvent = (id: string, revision: string) => {
    const current = events.get(id)
    if (!current) throw new ApiError(404, 'NOT_FOUND', 'событие уже удалено')
    if (current.revision !== revision) throw new ApiError(409, 'CONFLICT', 'событие изменилось')
    return current
  }

  return {
    ...createTaskTimingMock(task.task_id, date),
    async schedule() {
      return structuredClone(saved)
    },
    async createEvent(input, key) {
      const request = JSON.stringify(input)
      const previous = creations.get(key)
      if (previous) {
        if (previous.request !== request) throw new ApiError(409, 'CONFLICT', 'ключ создания уже использован')
        return structuredClone(previous.result)
      }
      const result = { ...input, id: `event-${eventCounter++}`, revision: 'e1' }
      events.set(result.id, result)
      creations.set(key, { request, result })
      eventsChanged()
      return structuredClone(result)
    },
    async updateEvent(id, input) {
      const current = requireEvent(id, input.revision)
      const result = { ...current, ...input, revision: `${current.revision}-saved` }
      events.set(id, result)
      eventsChanged()
      return structuredClone(result)
    },
    async removeEvent(id, revision) {
      requireEvent(id, revision)
      events.delete(id)
      eventsChanged()
    },
    async preview({ mode }) {
      const proposedTask = saved.blocks.find((block) => block.kind === 'task' && block.pinned) ?? task
      proposal = {
        id: `draft-${mode}-${saved.revision}`,
        base_revision: saved.revision,
        expires_at: time('23:59'),
        blocks: mode === 'remaining' ? [proposedTask] : [...visibleEvents(), proposedTask].sort(sortByStart),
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
      if (included && (!end || visibleEvents().some((event) =>
        Date.parse(event.start) < Date.parse(end) && Date.parse(event.end) > Date.parse(start)
      ))) throw new Error('Выбранное время конфликтует с фиксированным событием')
      saved = {
        ...saved,
        revision: `${saved.revision}-confirmed`,
        blocks: included && end ? [...visibleEvents(), {
          ...proposedTask,
          start,
          end,
          pinned: edit?.action === 'place' ? edit.pinned : proposedTask.pinned,
        }].sort(sortByStart) : visibleEvents(),
        untimed_task_ids: included ? [1002] : [1001, 1002],
        task_minutes: included ? 45 : 0,
      }
      confirmations.set(key, { request, result: saved })
      return structuredClone(saved)
    },
  }
}
