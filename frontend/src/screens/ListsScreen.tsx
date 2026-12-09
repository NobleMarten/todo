import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import type { Project } from '../api/types'
import { ColorSwatches } from '../components/ProjectPicker'
import { ProjectRow } from '../components/ProjectRow'
import { Logo, ScreenHeader } from '../components/ScreenHeader'
import { SkeletonRows } from '../components/Skeleton'
import {
  ChevronIcon,
  MoonIcon,
  PlusIcon,
  SearchIcon,
  SunIcon,
} from '../components/icons'
import { useProjects } from '../hooks/useProjects'
import { useSmartCounts } from '../hooks/useTasks'
import type { Theme } from '../hooks/useTheme'
import { plural, PROJECT_COLORS, PROJECT_NAME_MAX } from '../lib/format'

interface Props {
  theme: Theme
  onToggleTheme: () => void
}

export function ListsScreen({ theme, onToggleTheme }: Props) {
  const { projects, archived, loading, error, actionError, clearActionError, reload, create, update } = useProjects({
    withCounts: true,
  })
  const counts = useSmartCounts()
  const [showArchived, setShowArchived] = useState(false)

  return (
    <div className="screen">
      <div className="eyebrow">
        <Logo />
      </div>
      <ScreenHeader
        title="Списки"
        aside={counts ? `${counts.all} ${plural(counts.all, ['активная', 'активных', 'активных'])}` : undefined}
        right={
          <>
            <Link className="box-btn" to="/search" aria-label="поиск">
              <span className="box">
                <SearchIcon />
              </span>
            </Link>
            <button
              className="box-btn"
              onClick={onToggleTheme}
              aria-label={theme === 'dark' ? 'светлая тема' : 'тёмная тема'}
            >
              <span className="box">{theme === 'dark' ? <SunIcon /> : <MoonIcon />}</span>
            </button>
          </>
        }
      />

      {error && (
        <button className="error-bar" onClick={() => reload()}>
          {error} · повторить
        </button>
      )}
      {actionError && (
        <button className="error-bar" onClick={clearActionError}>
          {actionError}
        </button>
      )}

      <section className="lists-section">
        <div className="section-label">мои списки</div>
        <div className="rows">
          <ProjectRow to="/lists/inbox" name="входящие" color={null} active={counts?.inbox} />
          {loading && projects.length === 0 ? (
            <SkeletonRows count={4} variant="project" />
          ) : (
            projects.map((p) => (
              <ProjectRow
                key={p.id}
                to={`/lists/${p.id}`}
                name={p.name}
                color={p.color}
                active={p.counts?.active}
                overdue={p.counts?.overdue}
              />
            ))
          )}
          <NewProject onCreate={create} nextColor={PROJECT_COLORS[projects.length % PROJECT_COLORS.length]} />
        </div>
      </section>

      <nav className="lists-shortcuts" aria-label="Общие списки">
        <Link to="/lists/overdue" className="chip">
          Просрочено{counts ? ` · ${counts.overdue}` : ''}
        </Link>
        <Link to="/lists/all" className="chip">Все задачи</Link>
      </nav>

      {archived.length > 0 && (
        <section className="lists-section">
          <button
            className="section-label section-toggle"
            onClick={() => setShowArchived((v) => !v)}
            aria-expanded={showArchived}
          >
            в архиве · {archived.length}
            <ChevronIcon open={showArchived} />
          </button>
          {showArchived && (
            <div className="rows archived">
              {archived.map((p) => (
                <ProjectRow
                  key={p.id}
                  to={`/lists/${p.id}`}
                  name={p.name}
                  color={p.color}
                  action={
                    <button className="chip" onClick={() => update(p.id, { archived: false })}>
                      вернуть
                    </button>
                  }
                />
              ))}
            </div>
          )}
        </section>
      )}
      <div className="task-section">
        <Link to="/settings/planning" className="chip">настройки планирования</Link>
      </div>
    </div>
  )
}

/** Строка «новый список» с пунктирной рамкой; по нажатию раскрывается в форму. */
function NewProject({
  onCreate,
  nextColor,
}: {
  onCreate: (name: string, color: string) => Promise<Project | null>
  nextColor: string
}) {
  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const [color, setColor] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const n = name.trim()
    if (!n || busy) return
    setBusy(true)
    const created = await onCreate(n, color ?? nextColor)
    setBusy(false)
    if (created) {
      setName('')
      setColor(null)
      setOpen(false)
    }
  }

  if (!open) {
    return (
      <button className="new-project" onClick={() => setOpen(true)}>
        <PlusIcon />
        новый список
      </button>
    )
  }

  return (
    <form className="new-project open" onSubmit={submit}>
      <input
        className="text-input"
        value={name}
        onChange={(e) => setName(e.target.value)}
        placeholder="название списка"
        aria-label="название списка"
        maxLength={PROJECT_NAME_MAX}
        autoFocus
        onKeyDown={(e) => {
          if (e.key === 'Escape') setOpen(false)
        }}
      />
      <ColorSwatches value={color ?? nextColor} onPick={setColor} />
      <div className="form-actions">
        <button type="button" className="btn btn-ghost" onClick={() => setOpen(false)}>
          отмена
        </button>
        <button type="submit" className="btn btn-primary" disabled={!name.trim() || busy}>
          создать
        </button>
      </div>
    </form>
  )
}
