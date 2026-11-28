import { lazy, Suspense, useState } from 'react'
import type { DateStr, Task } from '../api/types'

const ScheduleContent = lazy(() => import('./ScheduleContent'))

export function DaySchedule({ date, tasks, canPlan = false }: { date: DateStr; tasks: Task[]; canPlan?: boolean }) {
  const [open, setOpen] = useState(false)
  return (
    <section className="task-section" aria-label="расписание дня">
      <div>
        <button type="button" className="chip" aria-expanded={open} onClick={() => setOpen((value) => !value)}>
          расписание дня
        </button>
      </div>
      {open && (
        <Suspense fallback={<p className="muted" role="status">загрузка расписания…</p>}>
          <ScheduleContent key={date} date={date} tasks={tasks} canPlan={canPlan} />
        </Suspense>
      )}
    </section>
  )
}
