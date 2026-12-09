import { useState } from 'react'
import { DoneRow } from '../components/DoneRow'
import { QuickAdd } from '../components/QuickAdd'
import { Logo } from '../components/ScreenHeader'
import { TaskRun } from '../components/TaskRun'
import { ErrorState } from '../components/ErrorState'
import { SkeletonRows } from '../components/Skeleton'
import { ChevronIcon } from '../components/icons'
import { useDay } from '../hooks/useDay'
import { useProjects } from '../hooks/useProjects'
import { dayHeading } from '../lib/date'
import { daySummary } from '../lib/format'
import type { Task } from '../api/types'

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
  const planned = day?.planned.filter(matches) ?? []
  const done = day?.done_today.filter(matches) ?? []
  const total = done.length + planned.length
  const projectById = new Map(projects.map((project) => [project.id, project]))
  const projectOf = (task: Task) => task.project_id === null ? undefined : projectById.get(task.project_id)

  return (
    <div className="screen">
      <div className="eyebrow today-eyebrow">
        <span className="today-date">{dayHeading(date)}</span>
        <Logo />
      </div>
      <header className="screen-header today-header">
        <div className="today-heading">
          <h1 className="screen-title today-title">Сегодня</h1>
          {total > 0 && (
            <p className={`today-summary ${done.length === total ? 'all-done' : ''}`}>
              {daySummary(done.length, total, 0)}
            </p>
          )}
        </div>
        <span className="today-project-filter-control">
          <select className="chip today-project-filter" aria-label="фильтр по проекту" value={filter}
            onChange={(event) => setProjectFilter(event.target.value)}>
            <option value="all">Все проекты</option>
            <option value="inbox">Входящие</option>
            {activeProjects.map((project) => <option value={project.id} key={project.id}>{project.name}</option>)}
          </select>
          <span className="today-project-filter-arrow"><ChevronIcon open /></span>
        </span>
      </header>

      <div className="task-section">
        <QuickAdd inline mode="simple" projects={activeProjects} placeholder="добавить задачу"
          label="новая задача" onAdd={async ({ title }) => await add(title, projectID) ? {} : null} />
      </div>

      {actionError && (
        <p className="inline-error" role="alert">
          {actionError}{' '}
          <button type="button" className="chip" onClick={clearActionError}>закрыть</button>
        </p>
      )}
      {error && <ErrorState message={error} onRetry={reload} />}
      {loading && <SkeletonRows count={3} />}

      {planned.length > 0 ? (
        <section className="task-section" aria-label="задачи на сегодня">
          <TaskRun
            run={planned} today={date} draggable={filter === 'all'} hideScheduledDate
            projectById={projectById} onToggle={toggle}
            onSetDue={(task, due) => update(task.id, { due_date: due })}
            onReorder={reorderPlanned}
            onDelete={(task) => remove(task.id)}
          />
        </section>
      ) : day && done.length === 0 && <p className="task-section muted">на сегодня пока нет задач</p>}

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
