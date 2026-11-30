import { useState } from 'react'
import type { FixedEvent, Schedule } from '../api/planning'
import { scheduleApi } from '../api/schedule'
import type { DateStr, Task } from '../api/types'
import { useCached } from '../hooks/useCached'
import { useOpenTask } from '../hooks/useOpenTask'
import { cache } from '../lib/cache'
import { PlanActions } from './PlanActions'
import { FixedEventForm } from './FixedEventForm'
import { scheduleWarning } from '../lib/scheduleDisplay'
import { ScheduleTimeline } from './ScheduleTimeline'
import './planning-fields.css'

export default function ScheduleContent({ date, tasks, canPlan }: { date: DateStr; tasks: Task[]; canPlan: boolean }) {
  const [planning, setPlanning] = useState(false)
  const [editor, setEditor] = useState<FixedEvent | 'new'>()
  const openTask = useOpenTask()
  const key = `schedule:${date}`
  const { data, loading, error, reload, set, notify } = useCached<Schedule>(key, () => scheduleApi.schedule(date), {
    errorText: 'не удалось загрузить расписание',
    topics: ['tasks', 'schedule'],
  })
  const tasksByID = new Map(tasks.map((task) => [task.id, task]))
  const openScheduledTask = (id: number) => openTask(id, tasksByID.get(id))
  const refresh = async () => {
    notify(['schedule'])
    // Supersede a GET that might have started before the event mutation.
    set((current) => current)
    await cache.fetch(key, () => scheduleApi.schedule(date))
    setEditor(undefined)
  }

  if (!data) {
    return loading ? <p className="muted" role="status">загрузка расписания…</p> : (
      <div className="card-chips">
        <p className="inline-error" role="alert">{error}</p>
        <button type="button" className="chip" onClick={reload}>повторить загрузку</button>
      </div>
    )
  }

  return (
    <>
      <p className="mono-num muted">{data.task_minutes} мин задач · лимит {data.capacity_minutes} мин · {data.zone}</p>
      {data.warnings.length > 0 && (
        <ul className="task-list" aria-label="предупреждения расписания">
          {data.warnings.map((warning) => <li key={warning} className="inline-error">{scheduleWarning(warning)}</li>)}
        </ul>
      )}
      <ScheduleTimeline blocks={data.blocks} date={data.date} zone={data.zone} onOpenTask={openScheduledTask}
        onEditEvent={editor || planning ? undefined : setEditor} />
      {data.untimed_task_ids.length > 0 && (
        <section className="task-section">
          <h2 className="section-label">без времени</h2>
          <ul className="task-list">
            {data.untimed_task_ids.map((id) => (
              <li key={id}>
                <button type="button" className="chip" onClick={() => openScheduledTask(id)}>
                  {tasksByID.get(id)?.title ?? `задача №${id}`}
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}
      {canPlan && !editor && <PlanActions date={date} zone={data.zone} tasks={tasks} onOpenTask={openScheduledTask} onPreviewChange={setPlanning}
        onConfirmed={(schedule) => {
          set(schedule)
          notify(['tasks', 'schedule'])
        }} />}
      {editor ? (
        <FixedEventForm key={editor === 'new' ? 'new' : editor.id} api={scheduleApi} date={date}
          zone={data.zone} event={editor === 'new' ? undefined : editor}
          onCancel={() => setEditor(undefined)} onChange={refresh} />
      ) : (
        <div><button type="button" className="chip" disabled={planning} onClick={() => setEditor('new')}>добавить событие</button></div>
      )}
    </>
  )
}
