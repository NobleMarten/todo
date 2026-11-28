const hour = 60 * 60 * 1000

function clockFormat(zone: string) {
  return new Intl.DateTimeFormat('en-GB', {
    timeZone: zone, calendar: 'iso8601', numberingSystem: 'latn', hourCycle: 'h23',
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
  })
}

function localMinute(formatter: Intl.DateTimeFormat, instant: number) {
  const parts = Object.fromEntries(formatter.formatToParts(instant).map(({ type, value }) => [type, value]))
  return `${parts.year.padStart(4, '0')}-${parts.month}-${parts.day}T${parts.hour}:${parts.minute}`
}

export function dateTimeInZone(start: string, zone: string): string {
  return localMinute(clockFormat(zone), Date.parse(start))
}

export function clockInZone(start: string, zone: string): string {
  return dateTimeInZone(start, zone).slice(11)
}

/** Round-trip each nearby offset: skipped wall times have no matches, repeated times have two. */
export function startsInZone(date: string, clock: string, zone: string): string[] {
  const local = `${date}T${clock}`
  const nominal = Date.parse(`${local}:00Z`)
  if (!Number.isFinite(nominal)) return []
  const formatter = clockFormat(zone)
  const offsets = new Set<number>()
  for (let hours = -36; hours <= 36; hours += 6) {
    const sample = nominal + hours * hour
    offsets.add((Date.parse(`${localMinute(formatter, sample)}:00Z`) - sample) / 60000)
  }
  return [...offsets].filter((minutes) => localMinute(formatter, nominal - minutes * 60000) === local)
    .sort((a, b) => b - a)
    .map((minutes) => {
      const sign = minutes < 0 ? '-' : '+'
      const absolute = Math.abs(minutes)
      const hh = String(Math.floor(absolute / 60)).padStart(2, '0')
      const mm = String(absolute % 60).padStart(2, '0')
      return `${local}:00${sign}${hh}:${mm}`
    })
}
