import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ApiError, errorText } from '../api/client'
import { getDay, getSuggestions, planDay } from '../api/day'
import { createTask, patchTask, reorderTasks } from '../api/tasks'
import type { DateStr, Day, Suggestions, Task, TaskPatch } from '../api/types'
import { todayStr } from '../lib/date'
import { scheduleDelete } from '../lib/pendingDelete'
import { notifyChanged } from '../lib/sync'
import { useCached } from './useCached'

function without(d: Day, ids: Set<number>): Day {
  return {
    ...d,
    planned: d.planned.filter((t) => !ids.has(t.id)),
    overdue: d.overdue.filter((t) => !ids.has(t.id)),
    carry_over: d.carry_over.filter((t) => !ids.has(t.id)),
    done_today: d.done_today.filter((t) => !ids.has(t.id)),
  }
}

/**
 * Экран «Сегодня» (GET /day) за локальную дату устройства — из общего кэша (hooks/useCached):
 * вернулись на вкладку — день виден сразу, свежий приходит в фоне. Мутации оптимистичные с откатом;
 * после ответа сервера день перечитывается — раскладку по блокам решает бэкенд.
 */
export function useDay() {
  // PWA может провисеть открытой всю ночь: вернулись на экран в новый день — ключ сменится, грузим новый день
  const [date, setDate] = useState<DateStr>(todayStr)
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === 'visible') setDate(todayStr())
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => document.removeEventListener('visibilitychange', onVisible)
  }, [])

  const c = useCached<Day>(`day:${date}`, () => getDay(date), { errorText: 'не удалось загрузить день' })
  const { set: setDay, refresh, notify } = c
  const day = c.data ?? null
  const [actionError, setActionError] = useState<string | null>(null)
  const dayRef = useRef(day)
  useLayoutEffect(() => {
    dayRef.current = day
  })

  const run = useCallback(
    async (optimistic: (d: Day) => Day, action: () => Promise<unknown>) => {
      const snapshot = dayRef.current
      if (snapshot) setDay(optimistic(snapshot))
      try {
        await action()
        notify()
        await refresh()
      } catch (e) {
        if (snapshot) setDay(snapshot)
        setActionError(errorText(e))
      }
    },
    [setDay, refresh, notify],
  )

  /** Выполнить / вернуть. Выполненная сразу уезжает в «готово», возвращённая — из него. */
  const toggle = useCallback(
    (task: Task) => {
      const done = !task.done
      return run(
        (d) => {
          const rest = without(d, new Set([task.id]))
          return done
            ? { ...rest, done_today: [{ ...task, done: true }, ...rest.done_today] }
            : { ...rest, planned: task.scheduled_for === d.date ? [...rest.planned, { ...task, done: false }] : rest.planned }
        },
        () => patchTask(task.id, { done }),
      )
    },
    [run],
  )

  const update = useCallback(
    (id: number, patch: TaskPatch) =>
      run(
        (d) => {
          const upd = (xs: Task[]) => xs.map((t) => (t.id === id ? { ...t, ...patch } : t))
          return { ...d, planned: upd(d.planned), overdue: upd(d.overdue), carry_over: upd(d.carry_over) }
        },
        () => patchTask(id, patch),
      ),
    [run],
  )

  /** Удалить (свайп влево) с «вернуть»: задача сразу пропадает из своего блока, запрос — через 5 с. */
  const remove = useCallback((id: number) => {
    const d = dayRef.current
    const task = d && [...d.planned, ...d.overdue, ...d.carry_over].find((t) => t.id === id)
    if (d) setDay(without(d, new Set([id])))
    scheduleDelete(id, task?.title ?? '')
  }, [setDay])

  const add = useCallback(async (title: string, projectID: number | null) => {
    setActionError(null)
    try {
      const task = await createTask({ title, project_id: projectID, scheduled_for: date })
      setDay((current) => {
        const snapshot = current ?? {
          date, planned: [], overdue: [], carry_over: [], done_today: [],
          counts: { planned: 0, done: 0, overdue: 0 },
        }
        if (snapshot.planned.some((item) => item.id === task.id)) return snapshot
        const planned = [...snapshot.planned, task]
        return { ...snapshot, planned, counts: { ...snapshot.counts, planned: planned.length } }
      })
      notify()
      void refresh()
      return true
    } catch (err) {
      if (err instanceof ApiError && err.status === 0) {
        setActionError('ответ не получен. Проверь список перед повторным добавлением.')
        void refresh()
      } else {
        setActionError(errorText(err, 'не удалось добавить задачу'))
      }
      return false
    }
  }, [date, notify, refresh, setDay])

  /** Новый порядок плана дня (полный список planned). */
  const reorderPlanned = useCallback(
    (ids: number[]) => {
      const d0 = dayRef.current
      if (!d0) return Promise.resolve()
      const byId = new Map(d0.planned.map((t) => [t.id, t]))
      return run(
        (d) => ({ ...d, planned: ids.map((id) => byId.get(id)).filter((t): t is Task => Boolean(t)) }),
        () => reorderTasks({ type: 'day', date: d0.date }, ids),
      )
    },
    [run],
  )

  return {
    day,
    date,
    loading: c.loading,
    error: c.error,
    actionError,
    clearActionError: () => setActionError(null),
    reload: c.reload,
    toggle,
    update,
    remove,
    add,
    reorderPlanned,
  }
}

/**
 * «Собрать день»: подсказки и сколько уже запланировано (для «начать день · N задач»).
 * Выбор живёт на экране; commit шлёт один POST /day/plan.
 */
export function useSuggestions() {
  const [date] = useState<DateStr>(todayStr)
  const [suggestions, setSuggestions] = useState<Suggestions | null>(null)
  const [plannedCount, setPlannedCount] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [s, d] = await Promise.all([getSuggestions(date), getDay(date)])
      const seen = new Set(s.overdue.map((task) => task.id))
      const carry = d.carry_over.filter((task) => !seen.has(task.id))
      const carried = new Set(carry.map((task) => task.id))
      setSuggestions({
        ...s,
        overdue: [...s.overdue, ...carry],
        due_soon: s.due_soon.filter((task) => !carried.has(task.id)),
        stale: s.stale.filter((task) => !carried.has(task.id)),
      })
      setPlannedCount(d.counts.planned)
    } catch (e) {
      setError(errorText(e, 'не удалось загрузить подсказки'))
    } finally {
      setLoading(false)
    }
  }, [date])

  useEffect(() => {
    load()
  }, [load])

  const commit = useCallback(
    async (ids: number[]) => {
      if (ids.length > 0) {
        await planDay(date, ids)
        notifyChanged()
      }
    },
    [date],
  )

  return { date, suggestions, plannedCount, loading, error, reload: load, commit }
}
