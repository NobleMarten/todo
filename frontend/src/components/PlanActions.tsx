import { useRef, useState } from 'react'
import { ApiError, errorText } from '../api/client'
import type { PlanEdit, Preview, Schedule, ScheduleBlock } from '../api/planning'
import { plannerApi, type PlanMode } from '../api/planner'
import type { DateStr, Task } from '../api/types'
import { scheduleWarning } from '../lib/scheduleDisplay'
import { clockInZone, startsInZone } from '../lib/zonedClock'
import { ScheduleTimeline } from './ScheduleTimeline'

type Draft = { clock: string; start: string; pinned: boolean; excluded: boolean }
const reasons: Record<string, string> = {
  UPCOMING_DEADLINE: 'близкий или просроченный дедлайн',
  PRIORITY: 'следующая по порядку приоритетов',
  NO_CAPACITY: 'превышает оставшийся лимит нагрузки',
  EXCLUDED_BY_USER: 'исключена из автоплана',
  NO_SLOT: 'нет подходящего непрерывного окна',
}

function editsFor(
  offered: (ScheduleBlock & { kind: 'task' })[],
  drafts: Record<number, Draft>,
): PlanEdit[] {
  return offered.flatMap((block): PlanEdit[] => {
    const draft = drafts[block.task_id]
    if (!draft) return []
    if (draft.excluded) return [{ task_id: block.task_id, action: 'exclude' }]
    return [{ task_id: block.task_id, action: 'place', start: draft.start, pinned: draft.pinned }]
  })
}

export function PlanActions({ date, zone, tasks, onConfirmed, onOpenTask, onPreviewChange }: {
  date: DateStr
  zone: string
  tasks: Task[]
  onConfirmed: (schedule: Schedule) => void
  onOpenTask: (id: number) => void
  onPreviewChange: (active: boolean) => void
}) {
  const [preview, setPreview] = useState<Preview>()
  const [mode, setMode] = useState<PlanMode>('full')
  const [drafts, setDrafts] = useState<Record<number, Draft>>({})
  const [key, setKey] = useState('')
  const [error, setError] = useState('')
  const [status, setStatus] = useState('')
  const [busy, setBusy] = useState(false)
  const [stale, setStale] = useState(false)
  const [review, setReview] = useState<Awaited<ReturnType<typeof plannerApi.review>>>()
  const working = useRef(false)

  const run = async (action: () => Promise<void>, fallback: string) => {
    if (working.current) return
    working.current = true
    setBusy(true)
    setError('')
    setStatus('')
    try {
      await action()
    } catch (err) {
      if (err instanceof ApiError && err.code === 'PLAN_PLACEMENT_CONFLICT') {
        setError('время пересекается с другим блоком или выходит за доступное окно. Поправь интервал.')
      } else if (err instanceof ApiError && err.status === 409) {
        setStale(true)
        setError('план изменился или время предложения истекло. Обнови предложение перед подтверждением.')
      } else {
        setError(errorText(err, fallback))
      }
    } finally {
      working.current = false
      setBusy(false)
    }
  }

  const offer = (nextMode: PlanMode) => void run(async () => {
    onPreviewChange(true)
    try {
      setPreview(await plannerApi.preview(date, nextMode))
    } catch (err) {
      if (!preview) onPreviewChange(false)
      throw err
    }
    setMode(nextMode)
    setDrafts({})
    setKey(crypto.randomUUID())
    setStale(false)
    setReview(undefined)
  }, 'не удалось составить план')

  const change = (id: number, draft: Draft) => {
    setDrafts((previous) => ({ ...previous, [id]: draft }))
    setKey(crypto.randomUUID())
  }

  const offeredIDs = new Set(preview?.reasons.map(({ task_id }) => task_id))
  const offered = preview?.blocks.filter((block): block is ScheduleBlock & { kind: 'task' } =>
    block.kind === 'task' && offeredIDs.has(block.task_id),
  ) ?? []
  const displayed = preview?.blocks.flatMap((block): ScheduleBlock[] => {
    if (block.kind === 'free' && Object.keys(drafts).length > 0) return []
    if (block.kind !== 'task' || !offeredIDs.has(block.task_id)) return [block]
    const draft = drafts[block.task_id]
    if (draft?.excluded) return []
    if (!draft?.start) return [block]
    const duration = Date.parse(block.end) - Date.parse(block.start)
    return [{ ...block, start: draft.start, end: new Date(Date.parse(draft.start) + duration).toISOString(), pinned: draft.pinned }]
  }).sort((a, b) => Date.parse(a.start) - Date.parse(b.start)) ?? []
  const changesPlan = offered.length > 0 || preview?.unplaced.some((task) => task.had_slot)
  const invalid = Object.values(drafts).some((draft) => !draft.excluded && !draft.start)

  const confirm = () => {
    if (!preview || invalid || stale) return
    void run(async () => {
      const updated = await plannerApi.confirm(preview, editsFor(offered, drafts), key)
      onConfirmed(updated)
      setPreview(undefined)
      onPreviewChange(false)
      setStatus('план сохранён')
    }, 'не удалось подтвердить план')
  }

  return (
    <section className="task-section" aria-label="автопланирование" aria-busy={busy}>
      {error && <p className="inline-error" role="alert">{error}</p>}
      {status && <p role="status">{status}</p>}
      {preview ? (
        <>
          <h2 className="section-label">предложение плана</h2>
          <p className="mono-num muted">предложено {preview.task_minutes} мин · лимит {preview.capacity_minutes} мин</p>
          {preview.warnings.map((code) => <p key={code} className="inline-error">{scheduleWarning(code)}</p>)}
          <ScheduleTimeline date={date} zone={zone} blocks={displayed} />
          {offered.map((block) => {
            const id = block.task_id
            const draft = drafts[id] ?? {
              clock: clockInZone(block.start, zone), start: block.start, pinned: block.pinned, excluded: false,
            }
            const options = draft.clock ? startsInZone(date, draft.clock, zone) : []
            const reason = preview.reasons.find((item) => item.task_id === id)
            return (
              <fieldset key={id} className="planning-fields" disabled={busy || stale}>
                <legend>{block.title}</legend>
                {reason && <span className="muted">{reasons[reason.code] ?? 'задача вошла в предложение'}</span>}
                <div className="card-chips">
                  <input className="text-input" type="time" aria-label={`начало: ${block.title}`}
                    value={draft.clock} disabled={draft.excluded} onChange={(event) => {
                      const clock = event.target.value
                      const choices = startsInZone(date, clock, zone)
                      change(id, { ...draft, clock, start: choices.length === 1 ? choices[0] : '' })
                    }} />
                  {options.length > 1 && !draft.excluded && (
                    <select className="text-input" aria-label={`смещение UTC: ${block.title}`}
                      value={options.find((option) => Date.parse(option) === Date.parse(draft.start)) ?? ''}
                      onChange={(event) => change(id, { ...draft, start: event.target.value })}>
                      <option value="">выбери смещение</option>
                      {options.map((option) => <option key={option} value={option}>UTC{option.slice(-6)}</option>)}
                    </select>
                  )}
                  <button type="button" className="chip" aria-pressed={draft.pinned} disabled={draft.excluded}
                    onClick={() => change(id, { ...draft, pinned: !draft.pinned })}>закрепить</button>
                  <button type="button" className="chip" aria-pressed={draft.excluded}
                    onClick={() => change(id, { ...draft, excluded: !draft.excluded })}>исключить</button>
                </div>
                {draft.excluded && reason?.had_slot && (
                  <span className="muted">при подтверждении текущее время будет снято</span>
                )}
                {!draft.excluded && !draft.start && options.length <= 1 && (
                  <span className="inline-error">укажи существующее локальное время</span>
                )}
              </fieldset>
            )
          })}
          {preview.unplaced.length > 0 && (
            <>
              <h3 className="section-label">не вошло в план</h3>
              <ul className="task-list">
                {preview.unplaced.map((item) => (
                  <li key={item.task_id}>
                    {item.title ?? tasks.find((task) => task.id === item.task_id)?.title ?? `задача №${item.task_id}`}
                    {' · '}{reasons[item.code] ?? 'нет подходящего окна'}
                    {item.had_slot && ' · при подтверждении текущее время будет снято'}
                  </li>
                ))}
              </ul>
            </>
          )}
          <div className="card-chips">
            {stale ? (
              <button type="button" className="chip" disabled={busy} onClick={() => offer(mode)}>обновить предложение</button>
            ) : (
              <button type="button" className="btn btn-primary" disabled={busy || invalid || !changesPlan}
                onClick={confirm}>подтвердить план</button>
            )}
            <button type="button" className="chip" disabled={busy} onClick={() => {
              setPreview(undefined)
              onPreviewChange(false)
              setError('')
            }}>отклонить</button>
          </div>
        </>
      ) : (
        <>
          <div className="card-chips">
            <button type="button" className="chip" disabled={busy} onClick={() => offer('full')}>составить план дня</button>
            <button type="button" className="chip" disabled={busy} onClick={() => offer('remaining')}>перепланировать</button>
            <button type="button" className="chip" disabled={busy} onClick={() => void run(async () => {
              setReview(await plannerApi.review(date))
            }, 'не удалось загрузить обзор дня')}>обзор дня</button>
          </div>
          {review && (
            <section className="task-section" aria-label="обзор дня">
              <p>готово {review.done_ids.length} · осталось {review.unfinished_ids.length}</p>
              <ul className="task-list">
                {review.unfinished_ids.map((id) => (
                  <li key={id}><button type="button" className="chip" onClick={() => onOpenTask(id)}>
                    {tasks.find((task) => task.id === id)?.title ?? `задача №${id}`}
                  </button></li>
                ))}
              </ul>
            </section>
          )}
        </>
      )}
    </section>
  )
}
