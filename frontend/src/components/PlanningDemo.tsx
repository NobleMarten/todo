import { useEffect, useState } from 'react'
import type { DateStr } from '../api/types'
import type { FixedEvent, PlanEdit, PlanningApi, Preview, Schedule, ScheduleBlock } from '../api/planning'
import { createPlanningMock } from '../api/planningMock'
import { FixedEventForm } from './FixedEventForm'
import TaskTimingForm from './TaskTimingForm'

const titles: Record<number, string> = { 1001: 'Разобрать конспект', 1002: 'Подготовить доклад' }
const warnings: Record<string, string> = {
  NO_CAPACITY: 'не хватает времени',
  UPCOMING_DEADLINE: 'ближайший дедлайн',
  OVER_CAPACITY: 'превышена доступная нагрузка',
}

export default function PlanningDemo({ date }: { date: DateStr }) {
  const [api] = useState(() => createPlanningMock(date))
  return <PlanningPanel api={api} date={date} />
}

function PlanningPanel({ api, date }: { api: PlanningApi; date: DateStr }) {
  const [schedule, setSchedule] = useState<Schedule>()
  const [preview, setPreview] = useState<Preview>()
  const [edits, setEdits] = useState<PlanEdit[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()
  const [confirmKey, setConfirmKey] = useState('')
  const [confirmed, setConfirmed] = useState(false)
  const [editingEvent, setEditingEvent] = useState<FixedEvent | 'new'>()
  const [showTaskTiming, setShowTaskTiming] = useState(false)

  useEffect(() => {
    let active = true
    api.schedule(date).then(
      (result) => { if (active) setSchedule(result) },
      () => { if (active) setError('не удалось загрузить расписание') },
    )
    return () => { active = false }
  }, [api, date])

  const run = async (action: () => Promise<void>) => {
    setBusy(true)
    setError(undefined)
    try {
      await action()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'не удалось обновить план')
    } finally {
      setBusy(false)
    }
  }

  const generate = (mode: 'full' | 'remaining') => run(async () => {
    setPreview(await api.preview({ date, mode }))
    setEdits([])
    setConfirmKey(crypto.randomUUID())
  })

  const edit = (change: PlanEdit) => {
    setEdits((previous) => [...previous.filter((item) => item.task_id !== change.task_id), change])
    setConfirmKey(crypto.randomUUID())
  }

  const displayedBlocks = preview?.blocks.flatMap((block): ScheduleBlock[] => {
    if (block.kind !== 'task') return [block]
    const change = edits.find((item) => item.task_id === block.task_id)
    if (change?.action === 'exclude') return []
    if (change?.action !== 'place') return [block]
    const duration = Date.parse(block.end) - Date.parse(block.start)
    return [{
      ...block,
      start: change.start,
      end: new Date(Date.parse(change.start) + duration).toISOString(),
      pinned: change.pinned,
    }]
  }).sort((a, b) => Date.parse(a.start) - Date.parse(b.start)) ?? schedule?.blocks ?? []

  const confirm = () => {
    if (!preview) return
    void run(async () => {
      setSchedule(await api.confirm({
        preview_id: preview.id,
        base_revision: preview.base_revision,
        edits,
      }, confirmKey))
      setPreview(undefined)
      setConfirmed(true)
    })
  }

  return (
    <section className="task-section" aria-label="расписание · тестовые данные" aria-busy={busy}>
      <h2 className="section-label">расписание · тестовые данные</h2>
      {error && <p className="inline-error" role="alert">{error}</p>}
      {schedule && (
        <>
          <p className="mono-num muted">
            {preview ? `предложено: ${preview.task_minutes}` : schedule.task_minutes} / {preview?.capacity_minutes ?? schedule.capacity_minutes} мин
          </p>
          {preview && <h3 className="section-label">предложение</h3>}
          <Timeline blocks={displayedBlocks} zone={schedule.zone}
            onEditEvent={!preview && !busy && !editingEvent ? setEditingEvent : undefined} />
          {(preview?.warnings ?? schedule.warnings).map((code) => (
            <p key={code} className="inline-error">{warnings[code] ?? code}</p>
          ))}
          {preview ? (
            <>
              {preview.blocks.map((block) => {
                if (block.kind !== 'task') return null
                const reason = preview.reasons.find((item) => item.task_id === block.task_id)
                const excluded = edits.some((item) => item.task_id === block.task_id && item.action === 'exclude')
                const placement = edits.find((item) => item.task_id === block.task_id)
                const pinned = placement?.action === 'place' ? placement.pinned : block.pinned
                const start = placement?.action === 'place' ? placement.start : block.start
                return (
                  <div className="card-chips" key={block.id}>
                    <span>{block.title}{reason ? ` · ${warnings[reason.code] ?? reason.code}` : ''}</span>
                    <button className="chip" disabled={busy} aria-pressed={excluded} onClick={() => {
                      if (excluded) edit({ task_id: block.task_id, action: 'place', start: block.start, pinned: block.pinned })
                      else edit({ task_id: block.task_id, action: 'exclude' })
                    }}>исключить</button>
                    <select className="text-input" aria-label={`начало: ${block.title}`}
                      disabled={busy || excluded} value={start.slice(11, 16)}
                      onChange={(event) => edit({
                        task_id: block.task_id,
                        action: 'place',
                        start: `${block.start.slice(0, 11)}${event.target.value}${block.start.slice(16)}`,
                        pinned,
                      })}>
                      <option value="11:30">11:30</option>
                      <option value="12:15">12:15</option>
                      <option value="10:30">10:30</option>
                    </select>
                    <button className="chip" disabled={busy || excluded} aria-pressed={pinned} onClick={() => (
                      edit({ task_id: block.task_id, action: 'place', start, pinned: !pinned })
                    )}>закрепить</button>
                  </div>
                )
              })}
              {preview.unplaced.length > 0 && <h3 className="section-label">не вошло в план</h3>}
              {preview.unplaced.map(({ task_id, code }) => (
                <p key={task_id}>{titles[task_id] ?? `Задача №${task_id}`} · {warnings[code] ?? code}</p>
              ))}
              <div className="card-chips">
                <button className="btn btn-primary" disabled={busy} onClick={confirm}>подтвердить план</button>
                <button className="btn" disabled={busy} onClick={() => { setPreview(undefined); setError(undefined) }}>отклонить</button>
              </div>
            </>
          ) : (
            <>
              {editingEvent ? (
                <FixedEventForm key={editingEvent === 'new' ? 'new' : editingEvent.id}
                  api={api} zone={schedule.zone} date={date}
                  event={editingEvent === 'new' ? undefined : editingEvent}
                  onCancel={() => setEditingEvent(undefined)}
                  onChange={async () => {
                    setSchedule(await api.schedule(date))
                    setEditingEvent(undefined)
                  }} />
              ) : (
                <div>
                  <button type="button" className="chip" onClick={() => setEditingEvent('new')}>добавить событие</button>
                </div>
              )}
              {schedule.untimed_task_ids.length > 0 && (
                <>
                  <h3 className="section-label">без времени</h3>
                  <ul className="task-list">
                    {schedule.untimed_task_ids.map((id) => (
                      <li key={id} className="card-chips">
                        {titles[id] ?? `Задача №${id}`}
                        {id === 1001 && (
                          <button className="chip" aria-expanded={showTaskTiming}
                            onClick={() => setShowTaskTiming((shown) => !shown)}>изменить время</button>
                        )}
                      </li>
                    ))}
                  </ul>
                </>
              )}
              {showTaskTiming && schedule.untimed_task_ids.includes(1001) && (
                <TaskTimingForm api={api} taskId={1001} demo />
              )}
              <div className="card-chips">
                <button className="btn btn-primary" disabled={busy || Boolean(editingEvent)} onClick={() => generate('full')}>составить план дня</button>
                {confirmed && (
                  <button className="btn" disabled={busy || Boolean(editingEvent)} onClick={() => generate('remaining')}>перепланировать</button>
                )}
              </div>
            </>
          )}
        </>
      )}
    </section>
  )
}

function Timeline({ blocks, zone, onEditEvent }: {
  blocks: ScheduleBlock[]
  zone: string
  onEditEvent?: (event: FixedEvent) => void
}) {
  const clock = new Intl.DateTimeFormat('ru', { timeZone: zone, hour: '2-digit', minute: '2-digit' })
  if (!blocks.length) return <p className="muted">нет блоков в расписании</p>
  return (
    <ol className="task-list">
      {blocks.map((block) => (
        <li key={block.id} className="task">
          <div className="task-row">
            <span className="mono-num muted">{clock.formatRange(new Date(block.start), new Date(block.end))}</span>
            <span className="schedule-block-title">{block.kind === 'free' ? 'свободно' : block.title}</span>
            {block.kind === 'event' && onEditEvent && (
              <button type="button" className="chip" aria-label={`изменить событие: ${block.title}`}
                onClick={() => onEditEvent(block)}>изменить</button>
            )}
            {block.kind === 'task' && block.pinned && <span className="badge">закреплено</span>}
          </div>
        </li>
      ))}
    </ol>
  )
}
