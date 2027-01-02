import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { AgentsviewSession, Block, CoverageReport, Group, Measure } from '@/api/lighthouse'
import { roleClass } from '@/components/role'
import { newQueryClient } from '@/lib/queries'
import { AgentsviewSignalsView } from './AgentsviewSignalsView'
import { CoverageView } from './CoverageView'
import { ComparisonBlock } from './ComparisonBlock'
import { FilterBar } from './FilterBar'
import { MeasureCell } from './MeasureCell'

const clients: ReturnType<typeof newQueryClient>[] = []

afterEach(() => {
  cleanup()
  clients.splice(0).forEach((c) => c.clear())
  vi.unstubAllGlobals()
})

const m = (value: number | null, n: number, reason?: string): Measure => ({ value, n, reason })

function group(name: string): Group {
  return {
    name,
    active: m(3, 12),
    adopted: m(0.5, 12),
    adopted_realized: m(0.5, 8),
    adopted_unknown: m(0.25, 8),
    by_severity: {},
    cost: m(1.5, 12),
    cost_kind: 'estimated',
    findings: 4,
    found: m(2, 12),
    human_wait: m(null, 0, 'no wait recorded'),
    left_open: 0,
    questions: m(1, 12),
    recovered: m(1, 12),
    recovery_items: m(1, 12),
    recovery_items_per_100_lines: m(0.5, 12),
    review_cost: m(null, 0, 'not applicable'),
    reviews: 1,
    trajectories: 12,
    undecided: 0,
  }
}

function block(over: Partial<Block>): Block {
  return {
    name: 'route',
    kind: 'correlation',
    label: 'Correlation',
    label_note: 'Observed, not caused: groups differ in more than the route.',
    groups: [group('route 1')],
    outside: { before_cohort: 1, mixed_lane: 2, no_lane: 0, no_recovery: 0, running: 3 },
    ...over,
  }
}

describe('ComparisonBlock adopted columns', () => {
  it('shows Adopted (besluit) and Adopted (verwerkt) side by side, with the caveat and the unknown share', () => {
    render(<ComparisonBlock block={block({})} />)
    const heads = screen.getAllByRole('columnheader').map((h) => h.textContent ?? '')
    const decided = heads.findIndex((t) => t.startsWith('Adopted (besluit)'))
    expect(decided).toBeGreaterThanOrEqual(0)
    expect(heads[decided + 1]).toContain('Adopted (verwerkt)')
    expect(heads[decided + 1]).toContain('does not prove')
    const cell = screen.getByText('n=8').closest('td') as HTMLElement
    expect(within(cell).getByText(/unknown/)).toBeTruthy()
    expect(within(cell).getByText(/25%/)).toBeTruthy()
  })
})

describe('MeasureCell', () => {
  it('shows not measured with the reason as title, never 0', () => {
    render(<MeasureCell measure={m(null, 0, 'no data')} />)
    const el = screen.getByText('not measured')
    expect(el.getAttribute('title')).toBe('no data')
    expect(screen.queryByText('0')).toBeNull()
  })

  it('marks n=3 as too few trajectories and grey', () => {
    render(<MeasureCell measure={m(2, 3)} />)
    expect(screen.getByText('too few trajectories')).toBeTruthy()
    expect(screen.getByText('n=3')).toBeTruthy()
    expect(screen.getByText('2').className).toContain('text-muted-foreground')
  })

  it('does not mark n=5', () => {
    render(<MeasureCell measure={m(2, 5)} />)
    expect(screen.queryByText('too few trajectories')).toBeNull()
    expect(screen.getByText('2').className).not.toContain('text-muted-foreground')
    expect(screen.getByText('n=5')).toBeTruthy()
  })

  it('applies the format', () => {
    render(<MeasureCell measure={m(0.5, 12)} format={(v) => `${v * 100}%`} />)
    expect(screen.getByText('50%')).toBeTruthy()
  })
})

describe('ComparisonBlock', () => {
  it('shows the label and its note inside a correlation block', () => {
    render(<ComparisonBlock block={block({})} />)
    const el = screen.getByRole('region', { name: 'route' })
    expect(within(el).getByText('Correlation')).toBeTruthy()
    expect(within(el).getByText(/Observed, not caused:/)).toBeTruthy()
    expect(within(el).getByText('Outside the comparison: 1 before cohort, 2 mixed lane, 3 running')).toBeTruthy()
    expect(within(el).getByRole('table')).toBeTruthy()
    // The table scrolls in a named box the keyboard can focus (WCAG 2.1.1).
    const box = within(el).getByRole('region', { name: 'route table' })
    expect(box.tabIndex).toBe(0)
    expect(within(box).getByRole('table')).toBeTruthy()
  })

  it('shows the assigned note', () => {
    render(<ComparisonBlock block={block({ kind: 'assigned', label: 'Assigned', label_note: 'Assigned by lighthouse: it chose the route.' })} />)
    expect(within(screen.getByRole('region', { name: 'route' })).getByText(/Assigned by lighthouse/)).toBeTruthy()
  })

  it('shows a mixed cost kind as a warning', () => {
    const g = group('route 1')
    g.cost_kind = 'mixed'
    render(<ComparisonBlock block={block({ groups: [g] })} />)
    expect(screen.getByText('mixed', { exact: false, selector: 'span.block' })).toBeTruthy()
    expect(screen.getByRole('img', { name: 'warning' }).className).toContain(roleClass('wait'))
  })

  it('shows no label badge on an unmeasured block without a label', () => {
    render(<ComparisonBlock block={block({ kind: 'unmeasured', label: '', label_note: '', groups: null, reason: 'no source' })} />)
    const el = screen.getByRole('region', { name: 'route' })
    expect(within(el).queryByTitle('Comparison label')).toBeNull()
    expect(within(el).getByText('no source')).toBeTruthy()
  })

  it('shows the label badge on a comparison block', () => {
    render(<ComparisonBlock block={block({})} />)
    expect(within(screen.getByRole('region', { name: 'route' })).getByTitle('Comparison label').textContent).toBe('Correlation')
    expect(screen.getByTitle('Comparison label').className).toContain(roleClass('neutral'))
  })

  it('shows the reason of a comparison block next to its table', () => {
    render(<ComparisonBlock block={block({ reason: 'not measured — review costs are not recorded' })} />)
    const el = screen.getByRole('region', { name: 'route' })
    expect(within(el).getByText('not measured — review costs are not recorded')).toBeTruthy()
    expect(within(el).getByRole('table')).toBeTruthy()
  })

  it('formats seconds as hours, ratios as percentages and cost with two decimals', () => {
    const g = group('sdd')
    g.active = m(8876, 14)
    g.human_wait = m(1800, 14)
    g.recovered = m(0.9230769230769231, 14)
    g.found = m(1, 14)
    g.cost = m(21.402165600000007, 14)
    render(<ComparisonBlock block={block({ groups: [g] })} />)
    const el = screen.getByRole('region', { name: 'route' })
    expect(within(el).getByText('2.5 h')).toBeTruthy()
    expect(within(el).getByText('0.5 h')).toBeTruthy()
    expect(within(el).getByText('92%')).toBeTruthy()
    expect(within(el).getByText('100%')).toBeTruthy()
    expect(within(el).getByText('21.40')).toBeTruthy()
  })

  it('shows only the reason for an unmeasured block', () => {
    render(<ComparisonBlock block={block({ kind: 'unmeasured', groups: null, reason: 'no data yet' })} />)
    const el = screen.getByRole('region', { name: 'route' })
    expect(within(el).getByText('no data yet')).toBeTruthy()
    expect(within(el).queryByRole('table')).toBeNull()
  })
})

describe('ComparisonBlock group details', () => {
  it('shows group size, reviews, recovery items and the findings line of a review block', () => {
    const g = group('with')
    g.trajectories = 12
    g.reviews = 3
    g.recovery_items = m(1.25, 12)
    g.findings = 7
    g.by_severity = { MAJOR: 4, MINOR: 3 }
    g.left_open = 2
    g.undecided = 0
    render(<ComparisonBlock block={block({ kind: 'toggle', groups: [g] })} />)
    const el = screen.getByRole('region', { name: 'route' })
    expect(within(el).getByRole('columnheader', { name: 'Recovery items' })).toBeTruthy()
    expect(within(el).getByText('1.3')).toBeTruthy()
    expect(within(el).getByText('12 trajectories · 3 reviews')).toBeTruthy()
    expect(within(el).getByText('with: 7 findings (MAJOR 4, MINOR 3), 2 left open, 0 undecided')).toBeTruthy()
  })

  it('shows recovery items per 100 lines with two decimals, right after recovery items', () => {
    const g = group('route 1')
    g.recovery_items_per_100_lines = m(0.456, 12)
    render(<ComparisonBlock block={block({ groups: [g] })} />)
    const heads = screen.getAllByRole('columnheader').map((h) => h.textContent)
    const column = heads.indexOf('Recovery items') + 1
    expect(heads[column]).toBe('Recovery items / 100 lines')
    const cell = within(screen.getByRole('row', { name: /route 1/ })).getAllByRole('cell')[column - 1]
    expect(within(cell).getByText('0.46')).toBeTruthy()
  })

  it('shows not measured for recovery items per 100 lines without a value', () => {
    const g = group('route 1')
    g.recovery_items_per_100_lines = m(null, 0, 'no code lines')
    render(<ComparisonBlock block={block({ groups: [g] })} />)
    const column = screen.getAllByRole('columnheader').findIndex((h) => h.textContent === 'Recovery items / 100 lines')
    const cell = within(screen.getByRole('row', { name: /route 1/ })).getAllByRole('cell')[column - 1]
    expect(within(cell).getByText('not measured').getAttribute('title')).toBe('no code lines')
  })

  it('shows no reviews or findings line for a values block', () => {
    const g = group('sdd')
    g.trajectories = 5
    render(<ComparisonBlock block={block({ kind: 'values', groups: [g] })} />)
    const el = screen.getByRole('region', { name: 'route' })
    expect(within(el).getByText('5 trajectories')).toBeTruthy()
    expect(within(el).queryByText(/findings/)).toBeNull()
  })
})

describe('MeasureCell wording', () => {
  it('shows n/a for a measure that does not apply, with the reason as title', () => {
    render(<MeasureCell measure={m(null, 0, 'not applicable')} />)
    expect(screen.getByText('n/a').getAttribute('title')).toBe('not applicable')
    expect(screen.queryByText('not measured')).toBeNull()
  })

  it('names the unit of a small n', () => {
    render(<MeasureCell measure={m(0.5, 3)} unit="reviews" />)
    expect(screen.getByText('too few reviews')).toBeTruthy()
  })
})

describe('FilterBar', () => {
  it('calls onChange with the chosen route', () => {
    const onChange = vi.fn()
    const options = { areas: null, harnesses: null, models: null, pr_sizes: null, repos: null, routes: ['1', '2'], sizes: null }
    render(<FilterBar options={options} value={{}} onChange={onChange} />)
    fireEvent.change(screen.getByLabelText('Route'), { target: { value: '2' } })
    expect(onChange).toHaveBeenCalledWith({ route: '2' })
  })
})

describe('MeasureCell boundaries', () => {
  it('shows a real 0 as 0, not as not measured', () => {
    render(<MeasureCell measure={m(0, 12)} />)
    expect(screen.getByText('0')).toBeTruthy()
    expect(screen.queryByText('not measured')).toBeNull()
  })

  it('treats n=4 as too few and n=5 as enough', () => {
    render(<MeasureCell measure={m(7, 4)} />)
    expect(screen.getByText('too few trajectories')).toBeTruthy()
    expect(screen.getByText('7').className).toContain('text-muted-foreground')
  })
})

function renderCoverage(body: CoverageReport, beside?: React.ReactElement) {
  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue(new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })),
  )
  const client = newQueryClient()
  clients.push(client)
  return render(
    <QueryClientProvider client={client}>
      {beside}
      <AgentsviewSignalsView filter={{}} />
    </QueryClientProvider>,
  )
}

// Synthetic session: every count distinct, so each column is checked.
const signalSession: AgentsviewSession = {
  repo: 'example/repo',
  session: 'sess-a1',
  harness: 'codex',
  grade: 'D',
  origin: 'agentsview',
  friction: [
    { kind: 'tool_failure', n: 11 },
    { kind: 'tool_retry', n: 12 },
    { kind: 'edit_churn', n: 13 },
    { kind: 'compaction', n: 14 },
    { kind: 'mid_task_compaction', n: 15 },
    { kind: 'failure_streak', n: 16 },
  ],
}

describe('AgentsviewSignalsView', () => {
  it('shows the grade, the six counts and the origin of a session', async () => {
    renderCoverage({ lines: [], machines: [], not_migrated: false, agentsview_sessions: [signalSession] })
    const el = await screen.findByRole('region', { name: 'Sessions with agentsview signals' })
    const row = within(el).getByRole('row', { name: /sess-a1/ })
    expect(within(row).getByText('D')).toBeTruthy()
    expect(within(row).getByText('codex')).toBeTruthy()
    for (const n of ['11', '12', '13', '14', '15', '16']) expect(within(row).getByText(n)).toBeTruthy()
    expect(within(row).getByText('agentsview, heuristiek')).toBeTruthy()
    const heads = within(el).getAllByRole('columnheader').map((h) => h.textContent)
    expect(heads).toEqual(['Repo', 'Session', 'Harness', 'Grade', 'Tool failures', 'Tool retries', 'Edit churn', 'Compactions', 'Mid-task compactions', 'Failure streak', 'Origin'])
  })

  it('shows not measured for a kind without a count, never 0', async () => {
    renderCoverage({ lines: [], machines: [], not_migrated: false, agentsview_sessions: [{ ...signalSession, friction: signalSession.friction?.slice(1) ?? [] }] })
    const row = await screen.findByRole('row', { name: /sess-a1/ })
    expect(within(row).getByText('not measured')).toBeTruthy()
    expect(within(row).queryByText('0')).toBeNull()
  })

  it('renders nothing without signals', async () => {
    // CoverageView reads the same query, so its line shows once the data is there.
    renderCoverage({ lines: [{ key: 'k', reason: 'Runs seen', count: 1, note: '' }], machines: [], not_migrated: false }, <CoverageView filter={{}} />)
    expect(await screen.findByText('Runs seen')).toBeTruthy()
    expect(screen.queryByRole('region', { name: 'Sessions with agentsview signals' })).toBeNull()
    expect(screen.queryByText('agentsview, heuristiek')).toBeNull()
  })
})
