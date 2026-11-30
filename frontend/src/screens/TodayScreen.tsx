import { useState } from 'react'
import { DoneRow } from '../components/DoneRow'
import { ProgressRing } from '../components/ProgressRing'
import { QuickAdd } from '../components/QuickAdd'
import { Logo } from '../components/ScreenHeader'
import { TaskRun } from '../components/TaskRun'
import { useCompleting } from '../hooks/useCompleting'
import { useOpenTask } from '../hooks/useOpenTask'
import { ErrorState } from '../components/ErrorState'
import { SkeletonRows } from '../components/Skeleton'
import { CheckIcon, ChevronIcon } from '../components/icons'
import { useDay } from '../hooks/useDay'
import { useProjects } from '../hooks/useProjects'
import { dayHeading, shortDate } from '../lib/date'
import { PRIORITY_LABEL, daySummary } from '../lib/format'
import type { Project, Task } from '../api/types'

export function TodayScreen() {
  const { day, date, loading, error, actionError, clearActionError, reload, toggle, update, add,
    remove, reorderPlanned } = useDay()
  const { all: projects, projects: activeProjects } = useProjects()
  const [projectFilter, setProjectFilter] = useState('all')
  const [showDone, setShowDone] = useState(false)

  const filter = projectFilter === 'all' || projectFilter === 'inbox' ||
    activeProjects.some((project) => String(project.id) === projectFilter) ? projectFilter : 'all'
  const projectID = filter === 'all' || filter === 'inbox' ? null : Number(filter)
  const matches = (task: Task) => filter === 'all' || task.project_id === projectID
  const [focus, ...remaining] = day?.planned.filter(matches) ?? []
  const done = day?.done_today.filter(matches) ?? []
  const total = done.length + (focus ? remaining.length + 1 : 0)
  const projectById = new Map(projects.map((project) => [project.id, project]))
  const projectOf = (task: Task) => task.project_id === null ? undefined : projectById.get(task.project_id)

  return (
    <div className="screen">
      <div className="eyebrow today-eyebrow">
        <span className="today-date">{dayHeading(date)}</span>
        <Logo />
      </div>
      <DayHeader done={done.length} total={total} pending={!day} />

      <div className="task-section">
        <QuickAdd inline mode="simple" projects={activeProjects} placeholder="добавить задачу"
          label="новая задача" onAdd={async ({ title }) => await add(title, projectID) ? {} : null} />
        <div>
          <span className="today-project-filter-control">
            <select className="chip today-project-filter" aria-label="фильтр по проекту" value={filter}
              onChange={(event) => setProjectFilter(event.target.value)}>
              <option value="all">Все проекты</option>
              <option value="inbox">Входящие</option>
              {activeProjects.map((project) => <option value={project.id} key={project.id}>{project.name}</option>)}
            </select>
            <span className="today-project-filter-arrow"><ChevronIcon open /></span>
          </span>
        </div>
      </div>

      {actionError && (
        <p className="inline-error" role="alert">
          {actionError}{' '}
          <button type="button" className="chip" onClick={clearActionError}>закрыть</button>
        </p>
      )}
      {error && <ErrorState message={error} onRetry={reload} />}
      {loading && <SkeletonRows count={3} />}

      {focus ? (
        <>
          <FocusCard task={focus} project={projectOf(focus)} today={date} onToggle={() => toggle(focus)} />
          {remaining.length > 0 && (
            <section className="task-section" aria-label="остальные задачи на сегодня">
              <TaskRun
                run={remaining} today={date} draggable={filter === 'all'} hideScheduledDate
                projectById={projectById} onToggle={toggle}
                onSetDue={(task, due) => update(task.id, { due_date: due })}
                onReorder={(ids) => reorderPlanned([focus.id, ...ids])}
                onDelete={(task) => remove(task.id)}
              />
            </section>
          )}
        </>
      ) : day && <p className="task-section muted">{done.length ? 'все задачи выполнены' : 'на сегодня пока нет задач'}</p>}

      {done.length > 0 && (
        <section className="task-section done-section">
          <button type="button" className="section-label section-toggle tone-none"
            onClick={() => setShowDone((value) => !value)} aria-expanded={showDone}>
            готово · {done.length}
            <ChevronIcon open={showDone} />
          </button>
          {showDone && done.map((task) => (
            <DoneRow key={task.id} task={task} project={projectOf(task)} onUndo={() => toggle(task)} />
          ))}
        </section>
      )}
    </div>
  )
}

/**
 * Шапка «Сегодня»: заголовок и краткий прогресс,
 * справа — кольцо прогресса дня. pending — данные ещё грузятся: только приветствие.
 */
function DayHeader({ done, total, pending }: { done: number; total: number; pending?: boolean }) {
  const all = total > 0 && done === total
  return (
    <header className="screen-header today-header">
      <div className="today-heading">
        <h1 className="screen-title today-title">Сегодня</h1>
        {!pending && <p className={`today-summary ${all ? 'all-done' : ''}`}>{daySummary(done, total, 0)}</p>}
      </div>
      {total > 0 && (
        <ProgressRing value={done / total} done={all} label={`выполнено ${done} из ${total}`}>
          {all ? <CheckIcon /> : <span className="today-ring-num">{done}/{total}</span>}
        </ProgressRing>
      )}
    </header>
  )
}

interface FocusProps {
  task: Task
  project?: Project
  today: string
  onToggle: () => void
}

/** «Фокус дня» — первая задача плана, крупно и в рамке акцента. */
function FocusCard({ task, project, today, onToggle }: FocusProps) {
  const openTask = useOpenTask()
  const check = useCompleting(false, onToggle)
  const stats = task.subtask_stats
  const overdue = task.due_date !== null && task.due_date < today

  return (
    <section className={`focus-card ${check.completing ? 'completing' : ''}`} aria-label="фокус дня">
      <span className="focus-label">фокус дня</span>
      <div className="focus-row">
        <button
          className="check-hit"
          onClick={check.onClick}
          aria-label={`выполнить: ${task.title}`}
          aria-pressed={check.checked}
          title={PRIORITY_LABEL[task.priority]}
        >
          <span className={`check prio-${task.priority} ${check.checked ? 'checked pop' : ''}`}>
            {check.checked && <CheckIcon />}
          </span>
        </button>
        <button className="focus-main" onClick={() => openTask(task.id, task)}>
          <span className="focus-title">{task.title}</span>
          {(project || task.due_date || (stats && stats.total > 0)) && (
            <span className="task-meta">
              {project && (
                <>
                  <span className="dot" style={{ background: project.color }} />
                  {project.name}
                </>
              )}
              {stats && stats.total > 0 && (
                <span className="mono-num">
                  {project && ' · '}
                  {stats.done}/{stats.total}
                </span>
              )}
              {task.due_date && (
                <span className={`badge ${overdue ? 'badge-danger' : ''}`} title="дедлайн">
                  {shortDate(task.due_date)}
                </span>
              )}
            </span>
          )}
        </button>
      </div>
    </section>
  )
}
