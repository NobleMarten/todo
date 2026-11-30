import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { ApiError, errorText } from '../api/client'
import type { TaskTiming, TaskTimingApi, TaskTimingPatch } from '../api/taskTiming'
import { clockInZone, startsInZone } from '../lib/zonedClock'
import './planning-fields.css'

type TimingDraft = Omit<TaskTiming, 'revision' | 'starts_at'> & { clock: string; startChoice: string }

function toDraft(timing: TaskTiming, zone: string): TimingDraft {
  const { starts_at, scheduled_for, duration_minutes, pinned, exclude_from_auto_plan } = timing
  const clock = starts_at ? clockInZone(starts_at, zone) : ''
  const minute = (start: string) => Math.floor(Date.parse(start) / 60000)
  const startChoice = clock && scheduled_for && starts_at
    ? startsInZone(scheduled_for, clock, zone).find((option) => minute(option) === minute(starts_at)) ?? ''
    : ''
  return { scheduled_for, duration_minutes, pinned, exclude_from_auto_plan, clock: startChoice ? clock : '', startChoice }
}

export default function TaskTimingForm({ api, taskId, demo = false }: {
  api: TaskTimingApi
  taskId: number
  demo?: boolean
}) {
  const [saved, setSaved] = useState<{ timing: TaskTiming; draft: TimingDraft; zone: string }>()
  const [draft, setDraft] = useState<TimingDraft>()
  const [saving, setSaving] = useState(false)
  const submitting = useRef(false)
  const [status, setStatus] = useState('')
  const [error, setError] = useState('')
  const [loadAttempt, setLoadAttempt] = useState(0)
  const [loading, setLoading] = useState(true)
  const [conflict, setConflict] = useState(false)
  const [customDuration, setCustomDuration] = useState(false)

  const date = draft?.scheduled_for
  const clock = draft?.clock
  const zone = saved?.zone
  const starts = useMemo(() => date && clock && zone ? startsInZone(date, clock, zone) : [], [date, clock, zone])
  const selectedStart = starts.length === 1 ? starts[0] : draft?.startChoice || null

  useEffect(() => {
    let active = true
    Promise.all([api.taskTiming(taskId), api.zone?.() ?? 'UTC']).then(([timing, zone]) => {
      if (!active) return
      const value = toDraft(timing, zone)
      setDraft(value)
      setSaved({ timing, draft: value, zone })
      setConflict(false)
      setLoading(false)
    }).catch((err: unknown) => {
      if (!active) return
      setError(errorText(err, 'не удалось загрузить время задачи'))
      setLoading(false)
    })
    return () => { active = false }
  }, [api, taskId, loadAttempt])

  const reload = () => {
    setError('')
    setStatus('')
    setLoading(true)
    setLoadAttempt((attempt) => attempt + 1)
  }

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!saved || !draft || submitting.current || loading || conflict) return
    setStatus('')
    setError('')
    if (draft.clock && !selectedStart) {
      setError(starts.length ? 'выбери смещение для повторяющегося часа' : 'этого времени в выбранном часовом поясе нет')
      return
    }
    const patch: TaskTimingPatch = { revision: saved.timing.revision }
    for (const field of ['scheduled_for', 'duration_minutes', 'pinned', 'exclude_from_auto_plan'] as const) {
      if (draft[field] !== saved.draft[field]) Object.assign(patch, { [field]: draft[field] })
    }
    if (draft.clock !== saved.draft.clock || draft.startChoice !== saved.draft.startChoice ||
        (draft.scheduled_for !== saved.draft.scheduled_for && draft.clock)) {
      patch.starts_at = selectedStart
    }
    if (Object.keys(patch).length === 1) {
      setStatus('изменений нет')
      return
    }
    submitting.current = true
    setSaving(true)
    try {
      const timing = await api.saveTaskTiming(taskId, patch)
      const value = toDraft(timing, saved.zone)
      setSaved({ timing, draft: value, zone: saved.zone })
      setDraft(value)
      setStatus(demo ? 'время сохранено в демо' : 'время сохранено')
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) setConflict(true)
      else setError(errorText(err, 'не удалось сохранить время задачи'))
    } finally {
      submitting.current = false
      setSaving(false)
    }
  }

  return (
    <>
      {error && <p className="inline-error" role="alert">{error}</p>}
      {loading && <p className="muted" role="status">загрузка времени…</p>}
      {conflict && <p className="inline-error" role="alert">задача изменилась. Твои правки остались в форме.</p>}
      {!loading && (!draft || conflict) && (
        <div>
          <button type="button" className="chip" onClick={reload}>
            {conflict ? 'сбросить правки и загрузить время' : 'повторить загрузку'}
          </button>
        </div>
      )}
      {draft && (
        <form onSubmit={save} onChange={() => setStatus('')}>
          <fieldset className="planning-fields" disabled={saving || loading}>
            <legend>{demo ? 'тестовые значения' : 'часовой пояс'} · {zone}</legend>
            <label>день выполнения
              <input className="text-input" type="date" value={draft.scheduled_for ?? ''}
                onChange={(event) => setDraft({
                  ...draft, scheduled_for: event.target.value || null, clock: '', startChoice: '', pinned: false,
                })} />
            </label>
            <fieldset className="planning-fields">
              <legend>длительность</legend>
              <div className="card-chips">
                {[null, 15, 30, 45, 60].map((value) => (
                  <button key={value ?? 'empty'} type="button" className="chip"
                    aria-pressed={!customDuration && draft.duration_minutes === value}
                    onClick={() => {
                      setCustomDuration(false)
                      setStatus('')
                      setDraft({ ...draft, duration_minutes: value, pinned: value !== null && draft.pinned })
                    }}>{value === null ? 'без оценки' : `${value} мин`}</button>
                ))}
                <button type="button" className="chip" aria-expanded={customDuration}
                  onClick={() => setCustomDuration((value) => !value)}>другая</button>
              </div>
              {(customDuration || (draft.duration_minutes !== null && ![15, 30, 45, 60].includes(draft.duration_minutes))) && (
                <label>длительность, мин
                  <input className="text-input" type="number" min={1} max={1440}
                    value={draft.duration_minutes ?? ''} onChange={(event) => {
                      const duration = event.target.valueAsNumber
                      setDraft({
                        ...draft, duration_minutes: Number.isFinite(duration) ? duration : null,
                        pinned: Number.isFinite(duration) && draft.pinned,
                      })
                    }} />
                </label>
              )}
            </fieldset>
            <label>начало
              <input className="text-input" type="time" value={draft.clock} disabled={!draft.scheduled_for}
                onChange={(event) => setDraft({
                  ...draft, clock: event.target.value, startChoice: '', pinned: Boolean(event.target.value) && draft.pinned,
                })} />
            </label>
            {starts.length > 1 && (
              <label>смещение для повторяющегося часа
                <select className="text-input" required value={draft.startChoice}
                  onChange={(event) => setDraft({ ...draft, startChoice: event.target.value })}>
                  <option value="">выбери смещение</option>
                  {starts.map((start) => <option key={start} value={start}>UTC{start.slice(-6)}</option>)}
                </select>
              </label>
            )}
            <label className="planning-check">
              <input type="checkbox" checked={draft.pinned} disabled={!selectedStart || !draft.duration_minutes}
                onChange={(event) => setDraft({ ...draft, pinned: event.target.checked })} />
              закрепить интервал
            </label>
            <label className="planning-check">
              <input type="checkbox" checked={draft.exclude_from_auto_plan}
                onChange={(event) => setDraft({ ...draft, exclude_from_auto_plan: event.target.checked })} />
              исключить из автоплана
            </label>
            <div className="card-chips">
              <button className="btn btn-primary" disabled={conflict}>сохранить время</button>
              {status && <span role="status">{status}</span>}
            </div>
          </fieldset>
        </form>
      )}
    </>
  )
}
