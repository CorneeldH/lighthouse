import { describe, expect, it } from 'vitest'
import { formatAge, formatAgo, formatDate, formatDuration, formatPct, formatReset, formatSentAge } from './format'

describe('formatAge', () => {
  it('rounds down to the unit', () => {
    expect(formatAge(30)).toBe('< 1 min')
    expect(formatAge(60)).toBe('1 min')
    expect(formatAge(720)).toBe('12 min')
    expect(formatAge(3599)).toBe('59 min')
    expect(formatAge(3600)).toBe('1 h')
    expect(formatAge(10800)).toBe('3 h')
  })
})

describe('formatAgo', () => {
  it('formats the age between two instants in ms', () => {
    expect(formatAgo(130_000, 10_000)).toBe('2 min ago')
  })
  it('clamps a future instant to zero', () => {
    expect(formatAgo(0, 5_000)).toBe('< 1 min ago')
  })
})

describe('formatPct', () => {
  it('marks a lower bound', () => {
    expect(formatPct(42, false)).toBe('42%')
    expect(formatPct(42, true)).toBe('≥ 42%')
    expect(formatPct(0, false)).toBe('0%')
  })
})

describe('formatReset', () => {
  // Local-time constructors: the expectations hold in any time zone.
  const now = new Date(2026, 9, 27, 10, 0)

  it('is empty for an empty value', () => {
    expect(formatReset('', now)).toBe('')
  })

  it('shows only the time on the same local day', () => {
    expect(formatReset(new Date(2026, 9, 27, 14, 30).toISOString(), now)).toBe('14:30')
  })

  it('adds the weekday on another day', () => {
    // 2026-10-29 is a Thursday.
    expect(formatReset(new Date(2026, 9, 29, 16, 59).toISOString(), now)).toBe('Thu 16:59')
  })
})

describe('formatDuration', () => {
  it('shows hours and minutes', () => {
    expect(formatDuration(30)).toBe('< 1 min')
    expect(formatDuration(300)).toBe('5 min')
    expect(formatDuration(7200)).toBe('2 h')
    expect(formatDuration(7500)).toBe('2 h 5 min')
  })
})

describe('formatDate', () => {
  it('gives the day and month without a time or weekday', () => {
    expect(formatDate('2026-12-09T12:00:00Z')).toBe('Dec 9')
  })
})

describe('formatSentAge', () => {
  it.each([
    [-5, '<1m'],
    [30, '<1m'],
    [60, '1m'],
    [59 * 60, '59m'],
    [3600, '1h'],
    [2 * 3600 + 59 * 60, '2h'],
    [24 * 3600 - 1, '23h'],
    [24 * 3600, '1 day'],
    [9 * 24 * 3600 + 3600, '9 days'],
  ])('%i s is %s', (ageS, want) => {
    expect(formatSentAge(ageS)).toBe(want)
  })
})
