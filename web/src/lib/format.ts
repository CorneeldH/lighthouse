export function formatAge(ageS: number): string {
  if (ageS < 60) return '< 1 min'
  if (ageS < 3600) return `${Math.floor(ageS / 60)} min`
  return `${Math.floor(ageS / 3600)} h`
}

// The age from then to now (both in ms) as "<age> ago"; a future then reads as zero.
export function formatAgo(now: number, then: number): string {
  return `${formatAge(Math.max(0, (now - then) / 1000))} ago`
}

function hhmm(d: Date): string {
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

export function formatReset(resetAt: string, now: Date): string {
  if (resetAt === '') return ''
  const d = new Date(resetAt)
  if (d.toDateString() === now.toDateString()) return hhmm(d)
  return `${d.toLocaleDateString('en-US', { weekday: 'short' })} ${hhmm(d)}`
}

export function formatPct(pct: number, lowerBound: boolean): string {
  return `${lowerBound ? '≥ ' : ''}${pct}%`
}

export function formatDuration(ageS: number): string {
  if (ageS < 60) return '< 1 min'
  if (ageS < 3600) return `${Math.floor(ageS / 60)} min`
  const h = Math.floor(ageS / 3600)
  const m = Math.floor((ageS % 3600) / 60)
  return m === 0 ? `${h} h` : `${h} h ${m} min`
}

// Clock time "HH:MM" of an ISO timestamp, in local time.
export function formatClock(iso: string): string {
  return hhmm(new Date(iso))
}

// Day and month of an ISO timestamp ("Dec 9"), in local time.
export function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}

// The age of a machine's last sent, short: "<1m", "45m", "2h", "1 day", "9 days". A future time
// reads as "<1m".
export function formatSentAge(ageS: number): string {
  if (ageS < 60) return '<1m'
  if (ageS < 3600) return `${Math.floor(ageS / 60)}m`
  if (ageS < 24 * 3600) return `${Math.floor(ageS / 3600)}h`
  const d = Math.floor(ageS / (24 * 3600))
  return d === 1 ? '1 day' : `${d} days`
}
