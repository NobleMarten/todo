import { dateTimeInZone } from './zonedClock'

const warnings: Record<string, string> = {
  OVERLAP: 'интервалы пересекаются',
  OVER_CAPACITY: 'превышен лимит нагрузки',
}

export function scheduleWarning(code: string): string {
  return warnings[code] ?? 'проверь расписание дня'
}

export function scheduleIntervalLabel(start: string, end: string, date: string, zone: string): string {
  const localStart = dateTimeInZone(start, zone)
  const localEnd = dateTimeInZone(end, zone)
  const startsBefore = localStart.slice(0, 10) < date
  const endsAfter = localEnd.slice(0, 10) > date
  if (startsBefore && endsAfter) return 'весь день'
  if (startsBefore) return `до ${localEnd.slice(11)}`
  if (endsAfter) return `с ${localStart.slice(11)}`
  return `${localStart.slice(11)}–${localEnd.slice(11)}`
}
