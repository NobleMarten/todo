import { useEffect, useState, type FormEvent } from 'react'
import { ApiError, errorText } from '../api/client'
import type { PlanningSettings, PlanningSettingsApi, PlanningSettingsPatch } from '../api/planningSettings'
import { notifyChanged } from '../lib/sync'
import './planning-fields.css'

const days = ['пн', 'вт', 'ср', 'чт', 'пт', 'сб', 'вс']
const limits = [
  ['default_minutes', 'длительность по умолчанию', 1],
  ['max_task_minutes', 'максимальная нагрузка', 0],
  ['break_minutes', 'перерыв', 0],
  ['reserve_minutes', 'резерв', 0],
] as const

export function PlanningSettingsForm({ api }: { api: PlanningSettingsApi }) {
  const [saved, setSaved] = useState<PlanningSettings>()
  const [settings, setSettings] = useState<PlanningSettings>()
  const [loadAttempt, setLoadAttempt] = useState(0)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [conflict, setConflict] = useState(false)
  const [status, setStatus] = useState('')
  const [error, setError] = useState('')

  useEffect(() => {
    let active = true
    api.settings().then(
      (result) => {
        if (!active) return
        setSaved(result)
        setSettings(result)
        setConflict(false)
        setLoading(false)
      },
      (err) => {
        if (!active) return
        setError(errorText(err, 'не удалось открыть настройки'))
        setLoading(false)
      },
    )
    return () => { active = false }
  }, [api, loadAttempt])

  const reload = () => {
    setStatus('')
    setError('')
    setLoading(true)
    setLoadAttempt((attempt) => attempt + 1)
  }

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!settings || !saved || saving || loading || conflict) return
    setStatus('')
    setError('')
    const zone = settings.zone.trim()
    try {
      if (!zone || zone === 'Local') throw new RangeError()
      new Intl.DateTimeFormat('ru', { timeZone: zone })
    } catch {
      setError('укажите часовой пояс IANA, например Europe/Moscow')
      return
    }
    const windows = [...settings.windows].sort((a, b) => a.weekday - b.weekday || a.start.localeCompare(b.start))
    if (windows.some((window, index) =>
      window.start >= window.end ||
      (index > 0 && windows[index - 1].weekday === window.weekday && windows[index - 1].end > window.start),
    )) {
      setError('проверьте порядок времени и пересечения окон в одном дне')
      return
    }
    const patch: PlanningSettingsPatch = { revision: saved.revision }
    if (zone !== saved.zone) patch.zone = zone
    if (JSON.stringify(windows) !== JSON.stringify(saved.windows)) patch.windows = windows
    for (const [field] of limits) {
      if (settings[field] !== saved[field]) patch[field] = settings[field]
    }
    if (Object.keys(patch).length === 1) {
      setStatus('изменений нет')
      return
    }
    setSaving(true)
    try {
      const result = await api.saveSettings(patch)
      setSaved(result)
      setSettings(result)
      notifyChanged(undefined, ['schedule'])
      setStatus('настройки сохранены')
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setConflict(true)
      } else {
        setError(errorText(err, 'не удалось сохранить настройки'))
      }
    } finally {
      setSaving(false)
    }
  }

  return (
    <>
      {error && <p className="inline-error" role="alert">{error}</p>}
      {loading && <p className="muted" role="status">загрузка настроек…</p>}
      {conflict && (
        <div className="task-section">
          <p className="inline-error" role="alert">настройки изменились на другом устройстве. Твои правки остались в форме.</p>
          <button type="button" className="chip" disabled={loading} onClick={reload}>
            сбросить правки и загрузить настройки
          </button>
        </div>
      )}
      {!settings && !loading && (
        <button type="button" className="chip" onClick={reload}>повторить загрузку</button>
      )}
      {settings && (
        <form className="task-section" onSubmit={save} onChange={() => setStatus('')}>
          <fieldset className="planning-fields" disabled={saving || loading}>
            <legend>настройки планирования</legend>
            <label>часовой пояс
              <input className="text-input" value={settings.zone} onChange={(event) => (
                setSettings({ ...settings, zone: event.target.value })
              )} required />
            </label>
            {limits.map(([field, label, min]) => (
              <label key={field}>{label}, мин
                <input className="text-input" type="number" min={min} max={1440} required
                  value={Number.isFinite(settings[field]) ? settings[field] : ''}
                  onChange={(event) => setSettings({ ...settings, [field]: event.target.valueAsNumber })} />
              </label>
            ))}
          </fieldset>
          <fieldset className="planning-fields" disabled={saving || loading}>
            <legend>доступность по дням</legend>
            {settings.windows.map((window, index) => (
              <div className="card-chips" key={index}>
                <select className="text-input" value={window.weekday} aria-label={`день окна ${index + 1}`}
                  onChange={(event) => setSettings({
                    ...settings,
                    windows: settings.windows.map((item, i) => i === index ? { ...item, weekday: Number(event.target.value) } : item),
                  })}>
                  {days.map((day, i) => <option key={day} value={i + 1}>{day}</option>)}
                </select>
                {(['start', 'end'] as const).map((field) => (
                  <input key={field} className="text-input" type="time" required
                    aria-label={`${field === 'start' ? 'начало' : 'конец'} окна ${index + 1}`}
                    value={window[field]} onChange={(event) => setSettings({
                      ...settings,
                      windows: settings.windows.map((item, i) => i === index ? { ...item, [field]: event.target.value } : item),
                    })} />
                ))}
                <button type="button" className="chip" onClick={() => setSettings({
                  ...settings, windows: settings.windows.filter((_, i) => i !== index),
                })}>удалить окно</button>
              </div>
            ))}
            <button type="button" className="chip" onClick={() => setSettings({
              ...settings, windows: [...settings.windows, { weekday: 1, start: '09:00', end: '18:00' }],
            })}>добавить окно</button>
          </fieldset>
          <div className="card-chips">
            <button className="btn btn-primary" disabled={saving || loading || conflict}>сохранить настройки</button>
            {status && <p role="status">{status}</p>}
          </div>
        </form>
      )}
    </>
  )
}
