import type { Week } from '@/api/lighthouse'

export type WeekRow =
  | { kind: 'week'; week: Week }
  | { kind: 'quiet'; from: string; to: string; count: number; label: string }

/** A week is quiet when cost, questions, closed and recovered are all null or 0. */
export function isQuiet(w: Week): boolean {
  return !w.cost && !w.questions && !w.closed && !w.recovered
}

/** ISO 8601 year and week number of a `YYYY-MM-DD` date, parsed as UTC. */
export function isoWeek(start: string): { year: number; week: number } {
  const [y, m, d] = start.split('-').map(Number)
  const date = new Date(Date.UTC(y, m - 1, d))
  const dayNr = (date.getUTCDay() + 6) % 7 // Monday = 0
  date.setUTCDate(date.getUTCDate() - dayNr + 3) // Thursday of this week
  const year = date.getUTCFullYear()
  const jan1 = Date.UTC(year, 0, 1)
  const week = Math.floor((date.getTime() - jan1) / 86400000 / 7) + 1
  return { year, week }
}

function quietLabel(from: string, to: string): string {
  const a = isoWeek(from)
  const b = isoWeek(to)
  if (a.year !== b.year) return `wk ${a.week} ${a.year} – wk ${b.week} ${b.year}: no activity`
  if (a.week === b.week) return `wk ${a.week}: no activity`
  return `wk ${a.week}–${b.week}: no activity`
}

/** Collapses runs of consecutive quiet weeks into one row each. */
export function groupWeeks(weeks: Week[]): WeekRow[] {
  const rows: WeekRow[] = []
  let run: Week[] = []
  const flush = () => {
    if (run.length === 0) return
    const from = run[0].start
    const to = run[run.length - 1].start
    rows.push({ kind: 'quiet', from, to, count: run.length, label: quietLabel(from, to) })
    run = []
  }
  for (const w of weeks) {
    if (isQuiet(w)) {
      run.push(w)
    } else {
      flush()
      rows.push({ kind: 'week', week: w })
    }
  }
  flush()
  return rows
}
