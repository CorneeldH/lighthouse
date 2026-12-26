import { describe, expect, it } from 'vitest'
import type { Week } from '@/api/lighthouse'
import { groupWeeks, isoWeek, isQuiet } from './weekRows'

function mk(start: string, over: Partial<Week> = {}): Week {
  return { start, cost: null, questions: null, closed: null, recovered: null, ...over } as Week
}

// Consecutive Mondays starting at 2026-03-16 (ISO week 12 of 2026).
function mondays(n: number, from = '2026-03-16'): string[] {
  const t = Date.parse(from + 'T00:00:00Z')
  return Array.from({ length: n }, (_, i) =>
    new Date(t + i * 7 * 86400000).toISOString().slice(0, 10),
  )
}

describe('isoWeek', () => {
  it('handles year-end and year-start weeks', () => {
    expect(isoWeek('2026-12-28')).toEqual({ year: 2026, week: 53 })
    expect(isoWeek('2027-01-04')).toEqual({ year: 2027, week: 1 })
    expect(isoWeek('2026-01-05')).toEqual({ year: 2026, week: 2 })
  })
})

describe('isQuiet', () => {
  it('is quiet when all four are null or 0', () => {
    expect(isQuiet(mk('2026-03-16'))).toBe(true)
    expect(isQuiet(mk('2026-03-16', { cost: 0, questions: 0, closed: 0, recovered: 0 }))).toBe(true)
  })
  it('is not quiet when any measure is positive', () => {
    expect(isQuiet(mk('2026-03-16', { cost: 0.01 }))).toBe(false)
    expect(isQuiet(mk('2026-03-16', { closed: 1 }))).toBe(false)
    expect(isQuiet(mk('2026-03-16', { questions: 2 }))).toBe(false)
    expect(isQuiet(mk('2026-03-16', { recovered: 1 }))).toBe(false)
  })
})

describe('groupWeeks', () => {
  it('collapses runs of quiet weeks and keeps a week with a closed trajectory', () => {
    const d = mondays(44)
    const weeks = d.map((s, i) =>
      i < 3 ? mk(s, { cost: 1 }) : i === 23 ? mk(s, { closed: 1 }) : mk(s),
    )
    const rows = groupWeeks(weeks)
    expect(rows.map((r) => r.kind)).toEqual(['week', 'week', 'week', 'quiet', 'week', 'quiet'])
    const quiet = rows.filter((r) => r.kind === 'quiet')
    expect(quiet.map((r) => (r.kind === 'quiet' ? r.count : 0))).toEqual([20, 20])
    expect(rows[4]).toEqual({ kind: 'week', week: weeks[23] })
  })
  it('labels a range within one year', () => {
    const rows = groupWeeks(mondays(20).map((s) => mk(s)))
    expect(rows).toHaveLength(1)
    expect(rows[0]).toMatchObject({ kind: 'quiet', count: 20, label: 'wk 12–31: no activity' })
  })
  it('labels a single week', () => {
    const rows = groupWeeks([mk('2026-03-16')])
    expect(rows[0]).toMatchObject({ kind: 'quiet', count: 1, label: 'wk 12: no activity' })
  })
  it('labels a range across a year boundary', () => {
    const rows = groupWeeks(mondays(6, '2026-12-14').map((s) => mk(s)))
    expect(rows[0]).toMatchObject({ label: 'wk 51 2026 – wk 3 2027: no activity' })
  })
  it('returns [] for empty input', () => {
    expect(groupWeeks([])).toEqual([])
  })
})
