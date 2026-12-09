import { useState } from 'react'
import type { Task } from '../api/types'
import { Activity } from '../components/Activity'
import { DoneRow } from '../components/DoneRow'
import { EmptyState } from '../components/EmptyState'
import { Logo, ScreenHeader } from '../components/ScreenHeader'
import { ErrorState } from '../components/ErrorState'
import { SkeletonRows } from '../components/Skeleton'
import { StatsPanel } from '../components/StatsPanel'
import { SpinIcon } from '../components/icons'
import { useActivity } from '../hooks/useActivity'
import { useProjects } from '../hooks/useProjects'
import { useStats } from '../hooks/useStats'
import { useArchive } from '../hooks/useTasks'
import { addDays, dayHeading, timeOf, todayStr, toDateStr } from '../lib/date'
import { loadPeriod, savePeriod, type Period } from '../lib/stats'

/**
 * Экран «Итоги»: статистика за выбранный период, грид активности за год и выполненные задачи по дням,
 * свежие сверху; внизу — кто вошёл и «выйти».
 */
export function ArchiveScreen({ user, onLogout }: { user: string | null; onLogout: () => void }) {
  const [period, setPeriod] = useState<Period>(loadPeriod)
  const stats = useStats(period)
  const activity = useActivity()
  const archive = useArchive()
  const { all: projects } = useProjects()
  const projectById = new Map(projects.map((p) => [p.id, p]))
  const today = todayStr()

  return (
    <div className="screen">
      <div className="eyebrow">
        <Logo />
      </div>
      <ScreenHeader title="Итоги" />

      <StatsPanel
        period={period}
        onPeriod={(p) => {
          setPeriod(p)
          savePeriod(p)
        }}
        data={stats.data}
        loading={stats.loading}
        error={stats.error}
        onReload={stats.reload}
        projects={projectById}
        activity={
          <section>
            <h2 className="section-label stats-activity-title">активность</h2>
            <Activity
              counts={activity.counts}
              loading={activity.loading}
              error={activity.error}
              onReload={activity.reload}
            />
          </section>
        }
      />

      <div className="section-label stats-heading">выполненные</div>

      {archive.error && archive.items.length > 0 && (
        <button className="error-bar" onClick={() => archive.reload()}>
          {archive.error} · повторить
        </button>
      )}
      {archive.actionError && (
        <button className="error-bar" onClick={archive.clearActionError}>
          {archive.actionError}
        </button>
      )}

      {archive.loading && archive.items.length === 0 ? (
        <SkeletonRows count={5} />
      ) : archive.error && archive.items.length === 0 ? (
        <ErrorState message={archive.error} onRetry={() => archive.reload()} />
      ) : (
        archive.items.length === 0 && (
          <EmptyState
            art="done"
            title="выполненных задач пока нет"
            hint="отметь задачу — она появится здесь, а в гриде загорится квадратик"
          />
        )
      )}

      {byDay(archive.items).map(([day, tasks]) => (
        <section key={day} className="task-section archive-day">
          <div className="section-label">
            {dayLabel(day, today)} · {tasks.length}
          </div>
          <div className="group">
            {tasks.map((t) => (
              <DoneRow
                key={t.id}
                task={t}
                project={t.project_id !== null ? projectById.get(t.project_id) : undefined}
                aside={timeOf(t.done_at)}
                onUndo={() => archive.undo(t.id)}
              />
            ))}
          </div>
        </section>
      ))}

      {archive.items.length < archive.total && (
        <button className="btn btn-ghost archive-more" disabled={archive.loadingMore} onClick={archive.loadMore}>
          {archive.loadingMore ? <SpinIcon /> : `показать ещё · ${archive.total - archive.items.length}`}
        </button>
      )}

      <div className="account">
        {user && (
          <span className="account-login">
            вы вошли как <b>{user}</b>
          </span>
        )}
        <button className="btn btn-ghost" onClick={onLogout}>
          выйти
        </button>
      </div>
    </div>
  )
}

/** Группы по локальному дню done_at; задачи уже отсортированы по done_at desc. */
function byDay(tasks: Task[]): [string, Task[]][] {
  const groups = new Map<string, Task[]>()
  for (const t of tasks) {
    const key = t.done_at ? toDateStr(new Date(t.done_at)) : ''
    const list = groups.get(key)
    if (list) list.push(t)
    else groups.set(key, [t])
  }
  return [...groups]
}

function dayLabel(day: string, today: string): string {
  if (day === '') return 'без даты'
  if (day === today) return 'сегодня'
  if (day === addDays(today, -1)) return 'вчера'
  return dayHeading(day)
}
