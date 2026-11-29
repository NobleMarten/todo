import type { FixedEvent, ScheduleBlock } from '../api/planning'
import { scheduleIntervalLabel } from '../lib/scheduleDisplay'

export function ScheduleTimeline({ blocks, date, zone, onEditEvent, onOpenTask }: {
  blocks: ScheduleBlock[]
  date: string
  zone: string
  onEditEvent?: (event: FixedEvent) => void
  onOpenTask?: (id: number) => void
}) {
  if (!blocks.length) return <p className="muted">нет блоков в расписании</p>
  return (
    <ol className="task-list schedule-timeline">
      {blocks.map((block) => {
        const interval = scheduleIntervalLabel(block.start, block.end, date, zone)
        return (
          <li key={block.id} className="task">
            <div className="task-row schedule-block">
              <span className="mono-num muted">{interval}</span>
              {block.kind === 'task' && onOpenTask ? (
                <button type="button" className="task-main schedule-block-title" onClick={() => onOpenTask(block.task_id)}>
                  {block.title}
                </button>
              ) : (
                <span className="schedule-block-title">{block.kind === 'free' ? 'свободно' : block.title}</span>
              )}
              {block.kind === 'event' && onEditEvent && (
                <button type="button" className="chip" aria-label={`изменить событие: ${block.title}`}
                  onClick={() => onEditEvent(block)}>изменить</button>
              )}
              {block.kind === 'task' && (
                <span className="card-chips">
                  {block.pinned && <span className="badge">закреплено</span>}
                  {block.estimated && <span className="badge">оценка</span>}
                  {block.done && <span className="badge">готово</span>}
                </span>
              )}
            </div>
          </li>
        )
      })}
    </ol>
  )
}
