import { useRef, useState, type FormEvent } from 'react'
import { ApiError, errorText } from '../api/client'
import type { FixedEvent, ScheduleApi } from '../api/planning'
import { dateTimeInZone, startsInZone } from '../lib/zonedClock'

type Endpoint = { local: string; choice?: string }

function endpoint(instant: string, zone: string): Endpoint {
  const local = dateTimeInZone(instant, zone)
  const choice = startsInZone(local.slice(0, 10), local.slice(11), zone)
    .find((value) => Math.floor(Date.parse(value) / 60000) === Math.floor(Date.parse(instant) / 60000))
  return { local, choice }
}

function EndpointField({ label, value, zone, change }: {
  label: string
  value: Endpoint
  zone: string
  change: (value: Endpoint) => void
}) {
  const options = value.local ? startsInZone(value.local.slice(0, 10), value.local.slice(11), zone) : []
  return (
    <>
      <label>{label}
        <input className="text-input" type="datetime-local" required value={value.local}
          onChange={(event) => change({ local: event.target.value })} />
      </label>
      {options.length > 1 && (
        <label>{label} — смещение UTC
          <select className="text-input" required value={value.choice ?? ''}
            onChange={(event) => change({ ...value, choice: event.target.value })}>
            <option value="">выбери смещение</option>
            {options.map((option) => <option key={option} value={option}>UTC{option.slice(-6)}</option>)}
          </select>
        </label>
      )}
    </>
  )
}

export function FixedEventForm({ api, date, zone, event, onChange, onCancel }: {
  api: Pick<ScheduleApi, 'createEvent' | 'updateEvent' | 'removeEvent'>
  date: string
  zone: string
  event?: FixedEvent
  onChange: () => Promise<void>
  onCancel: () => void
}) {
  const [title, setTitle] = useState(event?.title ?? '')
  const [start, setStart] = useState<Endpoint>(() => event ? endpoint(event.start, zone) : { local: `${date}T09:00` })
  const [end, setEnd] = useState<Endpoint>(() => event ? endpoint(event.end, zone) : { local: `${date}T10:00` })
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [saving, setSaving] = useState(false)
  const [refreshPending, setRefreshPending] = useState(false)
  const [stale, setStale] = useState(false)
  const [error, setError] = useState('')
  const busy = useRef(false)
  const creation = useRef<{ payload: string; key: string } | null>(null)

  const run = async (action: () => Promise<unknown>, refresh = true) => {
    if (busy.current) return
    busy.current = true
    setSaving(true)
    setError('')
    let written = refreshPending
    try {
      await action()
      written ||= refresh
      if (refresh) await onChange()
    } catch (err) {
      if (written) {
        setRefreshPending(true)
        setError('изменение сохранено. Обнови расписание, чтобы увидеть результат.')
      } else if (err instanceof ApiError && (err.status === 409 || (event && err.status === 404))) {
        setStale(true)
        setError('событие изменилось или было удалено. Твои правки остались в форме.')
      } else {
        setError(errorText(err, 'не удалось сохранить изменение события'))
      }
    } finally {
      busy.current = false
      setSaving(false)
    }
  }

  const instant = (value: Endpoint, original?: string) => {
    if (!value.local) return undefined
    const options = startsInZone(value.local.slice(0, 10), value.local.slice(11), zone)
    const selected = options.length === 1 ? options[0] : options.find((item) => item === value.choice)
    // Preserve sub-minute precision when the user only edits the title.
    if (selected && original && Math.floor(Date.parse(selected) / 60000) === Math.floor(Date.parse(original) / 60000)) {
      return original
    }
    return selected
  }

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (stale || refreshPending || confirmDelete || busy.current) return
    const summary = title.trim()
    const from = instant(start, event?.start)
    const to = instant(end, event?.end)
    if (!summary || !from || !to || Date.parse(from) >= Date.parse(to)) {
      setError('укажи название и допустимый интервал: конец должен быть позже начала')
      return
    }
    const input = { title: summary, start: from, end: to }
    if (event) {
      const patch = {
        revision: event.revision,
        ...(input.title !== event.title && { title: input.title }),
        ...(input.start !== event.start && { start: input.start }),
        ...(input.end !== event.end && { end: input.end }),
      }
      if (Object.keys(patch).length === 1) {
        onCancel()
        return
      }
      void run(() => api.updateEvent(event.id, patch))
      return
    }
    const payload = JSON.stringify(input)
    if (creation.current?.payload !== payload) creation.current = { payload, key: crypto.randomUUID() }
    const key = creation.current.key
    void run(() => api.createEvent(input, key))
  }

  return (
    <form className="task-section" onSubmit={submit}>
      <fieldset className="planning-fields" disabled={saving}>
        <legend>{event ? 'изменить событие' : 'новое фиксированное событие'} · {zone}</legend>
        <label>название события
          <input className="text-input" value={title} required maxLength={120}
            onChange={(e) => setTitle(e.target.value)} />
        </label>
        <EndpointField label="начало события" value={start} zone={zone} change={setStart} />
        <EndpointField label="конец события" value={end} zone={zone} change={setEnd} />
        {error && <p className="inline-error" role="alert">{error}</p>}
        <div className="card-chips">
          <button className="btn btn-primary" disabled={confirmDelete || stale || refreshPending}>сохранить событие</button>
          <button type="button" className="chip" onClick={onCancel}>отмена</button>
          {refreshPending && (
            <button type="button" className="chip" onClick={() => void run(onChange, false)}>обновить расписание</button>
          )}
          {stale && (
            <button type="button" className="chip" onClick={() => void run(onChange, false)}>сбросить правки и обновить</button>
          )}
          {event && !stale && !refreshPending && (confirmDelete ? (
            <>
              <button type="button" className="chip chip-danger"
                onClick={() => void run(() => api.removeEvent(event.id, event.revision))}>
                подтвердить удаление
              </button>
              <button type="button" className="chip" onClick={() => setConfirmDelete(false)}>оставить событие</button>
            </>
          ) : (
            <button type="button" className="chip chip-danger" onClick={() => setConfirmDelete(true)}>удалить событие</button>
          ))}
        </div>
      </fieldset>
    </form>
  )
}
