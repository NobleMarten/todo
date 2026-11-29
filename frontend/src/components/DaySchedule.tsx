import { lazy, Suspense } from 'react'
import type { DateStr, Task } from '../api/types'

const ScheduleContent = lazy(() => import('./ScheduleContent'))
const PlanningDemo = import.meta.env.DEV && import.meta.env.VITE_PLANNING_DEMO === '1'
  ? lazy(() => import('./PlanningDemo'))
  : null

export function DaySchedule({ date, tasks, canPlan }: { date: DateStr; tasks: Task[]; canPlan: boolean }) {
  return (
    <section className="task-section" aria-label="расписание дня">
      <Suspense fallback={<p className="muted" role="status">загрузка расписания…</p>}>
        {PlanningDemo && canPlan ? <PlanningDemo key={date} date={date} />
          : <ScheduleContent key={date} date={date} tasks={tasks} canPlan={canPlan} />}
      </Suspense>
    </section>
  )
}
