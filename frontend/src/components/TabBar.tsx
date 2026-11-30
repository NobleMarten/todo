import { motion } from 'framer-motion'
import { Link } from 'react-router-dom'
import { ChartIcon, LinesIcon, TargetIcon, WeekIcon } from './icons'

const TABS = [
  { to: '/today', label: 'сегодня', icon: <TargetIcon size={20} />, match: (p: string) => p === '/today' },
  { to: '/week', label: 'неделя', icon: <WeekIcon size={20} />, match: (p: string) => p === '/week' },
  {
    to: '/lists',
    label: 'списки',
    icon: <LinesIcon size={20} />,
    match: (p: string) => p.startsWith('/lists') || p === '/settings/planning' || p === '/search',
  },
  { to: '/archive', label: 'итоги', icon: <ChartIcon size={20} />, match: (p: string) => p === '/archive' },
]

/** pathname — экран под открытой карточкой задачи, а не сам /task/:id. */
export function TabBar({ pathname }: { pathname: string }) {
  return (
    <nav className="tabbar" aria-label="разделы">
      {TABS.map((t) => {
        const active = t.match(pathname)
        return (
          <Link
            key={t.to}
            to={t.to}
            className={`tab ${active ? 'active' : ''}`}
            aria-current={active ? 'page' : undefined}
          >
            <span className="tab-icon">
              {/* подложка активной вкладки переезжает между вкладками (общий layoutId) */}
              {active && (
                <motion.span
                  layoutId="tab-pill"
                  className="tab-pill"
                  transition={{ type: 'spring', stiffness: 520, damping: 40 }}
                />
              )}
              {t.icon}
            </span>
            <span className="tab-label">{t.label}</span>
          </Link>
        )
      })}
    </nav>
  )
}
