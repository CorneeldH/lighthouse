import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { CoverageReport, TimelineReport } from '@/api/lighthouse'
import { newQueryClient } from '@/lib/queries'
import { CoverageView } from './CoverageView'
import { TimelineView } from './TimelineView'

const clients: ReturnType<typeof newQueryClient>[] = []

afterEach(() => {
  cleanup()
  clients.splice(0).forEach((c) => c.clear())
  vi.unstubAllGlobals()
})

function renderWith(body: unknown, ui: React.ReactElement) {
  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue(new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })),
  )
  const client = newQueryClient()
  clients.push(client)
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
}

const week = (start: string, cost: number | null, questions: number | null = null) => ({
  start,
  cost,
  questions,
  closed: null,
  recovered: null,
})

describe('TimelineView', () => {
  it('draws no rect for a null cost and a zero-height rect for cost 0', async () => {
    const body: TimelineReport = { weeks: [week('2026-01-05', null), week('2026-01-12', 0), week('2026-01-19', 4)], markers: [] , machines: [] }
    const { container } = renderWith(body, <TimelineView filter={{}} />)
    await screen.findByRole('img')
    expect(container.querySelector('rect[data-week="2026-01-05"]')).toBeNull()
    const zero = container.querySelector('rect[data-week="2026-01-12"]')
    expect(zero?.getAttribute('height')).toBe('0')
    expect(Number(container.querySelector('rect[data-week="2026-01-19"]')?.getAttribute('height'))).toBeGreaterThan(0)
  })

  it('draws bars and line in data colours and names them in the legend', async () => {
    const body: TimelineReport = { weeks: [week('2026-01-05', 3, 1), week('2026-01-12', 4, 2)], markers: [] , machines: [] }
    const { container } = renderWith(body, <TimelineView filter={{}} />)
    await screen.findByRole('img')
    expect(container.querySelector('rect[data-week]')?.getAttribute('class')).toContain('fill-data-1')
    expect(container.querySelector('polyline')?.getAttribute('class')).toContain('stroke-data-2')
    expect(container.querySelector('circle[data-questions]')?.getAttribute('class')).toContain('fill-data-2')
    expect(container.innerHTML).not.toMatch(/lh-|amber|sky-/)
    const legend = screen.getByText(/Bars/).closest('p') as HTMLElement
    expect(legend.textContent).toContain('Line')
    expect(legend.querySelector('.bg-data-1')).not.toBeNull()
    expect(legend.querySelector('.bg-data-2')).not.toBeNull()
  })

  it('draws a marker line with its text', async () => {
    const body: TimelineReport = {
      weeks: [week('2026-01-05', 1), week('2026-01-12', 2)],
      markers: [{ kind: 'release', text: 'v1.2 shipped', week: '2026-01-12' }],
      machines: [],
    }
    const { container } = renderWith(body, <TimelineView filter={{}} />)
    await screen.findByRole('img')
    expect(container.querySelector('line[data-marker]')).not.toBeNull()
    expect(container.querySelector('svg')?.textContent).toContain('v1.2 shipped')
  })

  it('draws a circle for a single-week and an isolated questions point', async () => {
    const body: TimelineReport = { weeks: [week('2026-01-05', 1, 2)], markers: [] , machines: [] }
    const one = renderWith(body, <TimelineView filter={{}} />)
    await screen.findByRole('img')
    expect(one.container.querySelector('circle[data-questions="2026-01-05"]')).not.toBeNull()
    cleanup()
    const gap: TimelineReport = { weeks: [week('2026-01-05', 1, 2), week('2026-01-12', 1, null), week('2026-01-19', 1, 3)], markers: [], machines: [] }
    const two = renderWith(gap, <TimelineView filter={{}} />)
    await screen.findByRole('img')
    expect(two.container.querySelectorAll('circle[data-questions]').length).toBe(2)
  })

  it('shows the weekly cost with two decimals in the table', async () => {
    const body: TimelineReport = { weeks: [week('2026-11-23', 1714.8993853000004)], markers: [] , machines: [] }
    const { container } = renderWith(body, <TimelineView filter={{}} />)
    await screen.findByRole('img')
    expect(container.querySelector('table.sr-only')?.textContent).toContain('1714.90')
  })

  it('shows No data yet for empty weeks', async () => {
    renderWith({ weeks: null, markers: null }, <TimelineView filter={{}} />)
    expect(await screen.findByText('No data yet')).toBeTruthy()
  })

  it('offers the same numbers in an sr-only table', async () => {
    const body: TimelineReport = { weeks: [week('2026-01-05', null, 3), week('2026-01-12', 0, 1)], markers: [] , machines: [] }
    const { container } = renderWith(body, <TimelineView filter={{}} />)
    await screen.findByRole('img')
    const table = container.querySelector('table.sr-only')
    expect(table).not.toBeNull()
    expect(table?.textContent).toContain('2026-01-12')
    expect(table?.textContent).toContain('not measured')
  })
})

describe('TimelineView closed and recovered', () => {
  it('shows closed and recovered per week in a visible table, null as not measured and 0 as 0', async () => {
    const body: TimelineReport = {
      weeks: [
        { start: '2026-01-05', cost: 1, questions: null, closed: null, recovered: null },
        { start: '2026-01-12', cost: 1, questions: null, closed: 3, recovered: 0 },
      ],
      markers: [],
      machines: [],
    }
    renderWith(body, <TimelineView filter={{}} />)
    const table = await screen.findByRole('table', { name: 'Closed and recovered per week' })
    expect(table.className).not.toContain('sr-only')
    const row = (await screen.findAllByRole('row')).find((r) => r.textContent?.startsWith('2026-01-12') && r.closest('table') === table)
    expect(row?.textContent).toBe('2026-01-1230')
    expect(table.textContent).toContain('not measured')
  })

  // Weekly Mondays from `from`; `n` weeks, all quiet.
  const quietWeeks = (from: string, n: number) =>
    Array.from({ length: n }, (_, i) => {
      const [y, m, day] = from.split('-').map(Number)
      const d = new Date(Date.UTC(y, m - 1, day + 7 * i))
      return { start: d.toISOString().slice(0, 10), cost: 0, questions: null, closed: null, recovered: null }
    })
  const active = (start: string, closed: number | null = null) => ({ start, cost: 1, questions: null, closed, recovered: null })
  // 2025-12-29 is ISO week 1 of 2026; 30 quiet weeks from 2026-01-05 are weeks 2-31; 2026-08-03 follows.
  const longQuiet = (): TimelineReport => ({
    weeks: [active('2025-12-29'), ...quietWeeks('2026-01-05', 30), active('2026-08-03')],
    markers: [],
    machines: [],
  })

  it('collapses a long quiet period into one summary row', async () => {
    renderWith(longQuiet(), <TimelineView filter={{}} />)
    const table = await screen.findByRole('table', { name: 'Closed and recovered per week' })
    expect(table.querySelectorAll('tbody tr').length).toBe(3)
    expect(table.textContent).toContain('wk 2–31: no activity')
  })

  it('keeps a week with one closed trajectory visible inside a quiet period', async () => {
    const quiet = (start: string) => ({ start, cost: null, questions: null, closed: null, recovered: null })
    const body: TimelineReport = {
      weeks: [quiet('2026-01-05'), quiet('2026-01-12'), { ...quiet('2026-01-19'), closed: 1 }, quiet('2026-01-26'), quiet('2026-02-02')],
      markers: [],
      machines: [],
    }
    renderWith(body, <TimelineView filter={{}} />)
    const table = await screen.findByRole('table', { name: 'Closed and recovered per week' })
    const rows = Array.from(table.querySelectorAll('tbody tr'))
    expect(rows.length).toBe(3)
    const shown = rows.find((r) => r.textContent?.startsWith('2026-01-19'))
    expect(shown?.querySelector('td')?.textContent).toBe('1')
    expect(rows.filter((r) => r.textContent?.includes('no activity')).length).toBe(2)
  })

  it('keeps all weeks in the sr-only table', async () => {
    const { container } = renderWith(longQuiet(), <TimelineView filter={{}} />)
    await screen.findByRole('img')
    expect(container.querySelectorAll('table.sr-only tbody tr').length).toBe(32)
  })

  it('does not cap the chart width', async () => {
    const { container } = renderWith(longQuiet(), <TimelineView filter={{}} />)
    await screen.findByRole('img')
    expect(container.querySelector('svg')?.getAttribute('class')).not.toContain('max-w-')
  })
})

describe('CoverageView', () => {
  it('does not repeat not measured from the note', async () => {
    const body: CoverageReport = {
      machines: [],
      not_migrated: false,
      lines: [
        { key: 'task_review', reason: 'task_review: no ledger', count: null, note: 'not measured; 3 indexed ledger findings' },
        { key: 'final_review', reason: 'final_review: no source', count: null, note: 'not measured' },
        { key: 'harness_codex', reason: 'Codex: no source', count: null, note: 'not measured until Explore/exploit' },
      ],
    }
    const { container } = renderWith(body, <CoverageView filter={{}} />)
    await screen.findByText('task_review: no ledger')
    expect(container.textContent).not.toMatch(/not measured\s*not measured/)
    expect(screen.getByText('3 indexed ledger findings')).toBeTruthy()
    expect(screen.getByText('until Explore/exploit')).toBeTruthy()
    expect(screen.getAllByText('not measured')).toHaveLength(3)
  })

  it('shows the missing tables of a not-migrated database', async () => {
    const body: CoverageReport = {
      machines: [],
      not_migrated: true,
      lines: [{ key: 'not_migrated', reason: 'database not migrated', count: null, note: 'missing tables: review_runs' }],
    }
    renderWith(body, <CoverageView filter={{}} />)
    expect(await screen.findByText('database not migrated')).toBeTruthy()
    expect(screen.getByText('missing tables: review_runs')).toBeTruthy()
  })

  it('shows not measured for a null count, never 0', async () => {
    const body: CoverageReport = {
      machines: [],
      not_migrated: false,
      lines: [
        { key: 'cost', reason: 'Cost per run', count: null, note: 'no cost recorded' },
        { key: 'runs', reason: 'Runs seen', count: 7, note: '' },
      ],
    }
    renderWith(body, <CoverageView filter={{}} />)
    expect(await screen.findByText('Cost per run')).toBeTruthy()
    expect(screen.getByText('not measured')).toBeTruthy()
    expect(screen.getByText('no cost recorded')).toBeTruthy()
    expect(screen.getByText('7')).toBeTruthy()
    expect(screen.queryByText('0')).toBeNull()
  })

  it('shows Loading while pending and a message for empty lines', async () => {
    renderWith({ lines: [], not_migrated: false }, <CoverageView filter={{}} />)
    expect(screen.getByText('Loading…')).toBeTruthy()
    expect(await screen.findByText('No coverage lines')).toBeTruthy()
    expect(screen.queryByText('Loading…')).toBeNull()
  })

  it('shows the not-migrated message', async () => {
    renderWith({ lines: null, not_migrated: true }, <CoverageView filter={{}} />)
    expect(await screen.findByText('database not migrated')).toBeTruthy()
  })
})
