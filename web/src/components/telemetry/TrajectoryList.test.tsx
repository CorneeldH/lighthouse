import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { ListRow } from '@/api/lighthouse'
import { newQueryClient } from '@/lib/queries'
import { TelemetryTab } from './TelemetryTab'
import { TrajectoryDetail } from './TrajectoryDetail'
import { TrajectoryList } from './TrajectoryList'

const clients: ReturnType<typeof newQueryClient>[] = []

afterEach(() => {
  cleanup()
  clients.splice(0).forEach((c) => c.clear())
  vi.unstubAllGlobals()
  window.location.hash = ''
})

const row = (over: Partial<ListRow>): ListRow => ({
  id: 1,
  repo: 'a/b',
  issue: 10,
  size: 'M',
  components: ['plan'],
  cost: 1,
  cost_kind: 'estimated',
  recovery: 'none',
  closed: true,
  ...over,
})

const json = (body: unknown, status = 200): Response =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

function mount(ui: React.ReactElement, handler: (url: string) => Response | Promise<Response>) {
  const fetchMock = vi.fn().mockImplementation((url: string) => Promise.resolve(handler(String(url))))
  vi.stubGlobal('fetch', fetchMock)
  const client = newQueryClient()
  clients.push(client)
  render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
  return fetchMock
}

const bodyRows = (): HTMLElement[] => screen.getAllByRole('row').slice(1)

describe('TrajectoryList', () => {
  const rows = [row({ id: 1, issue: 1, cost: null }), row({ id: 2, issue: 2, cost: 5 }), row({ id: 3, issue: 3, cost: 2 })]

  it('sorts cost with a null cost always last and shows it as not measured', async () => {
    mount(<TrajectoryList filter={{}} />, () => json({ trajectories: rows }))
    await screen.findByText('not measured')
    const issues = (): string[] => bodyRows().map((r) => within(r).getAllByRole('cell')[1].textContent ?? '')
    fireEvent.click(screen.getByRole('button', { name: /cost/i }))
    expect(issues()).toEqual(['3', '2', '1'])
    fireEvent.click(screen.getByRole('button', { name: /cost/i }))
    expect(issues()).toEqual(['2', '3', '1'])
  })

  it('scrolls the table in a named box whose controls the keyboard reaches', async () => {
    mount(<TrajectoryList filter={{}} />, () => json({ trajectories: rows }))
    const box = await screen.findByRole('region', { name: 'Trajectories table' })
    expect(box.hasAttribute('tabindex')).toBe(false)
    expect(within(box).getByRole('table')).toBeTruthy()
    expect(within(box).getAllByRole('button').length).toBeGreaterThan(0)
  })

  it('shows the cost with two decimals', async () => {
    mount(<TrajectoryList filter={{}} />, () => json({ trajectories: [row({ cost: 33.72249430000001, cost_kind: 'estimate' })] }))
    expect(await screen.findByText('33.72 (estimate)')).toBeTruthy()
  })

  it('shows recovery as a label and an empty size as not measured', async () => {
    mount(<TrajectoryList filter={{}} />, () =>
      json({ trajectories: [row({ id: 1, issue: 1, recovery: 'none_measured', size: '' }), row({ id: 2, issue: 2, recovery: 'recovered' })] }),
    )
    await screen.findByText('recovered')
    const cells = (i: number): string[] => within(bodyRows()[i]).getAllByRole('cell').map((c) => c.textContent ?? '')
    expect(cells(0)[2]).toBe('not measured')
    expect(cells(0)[4]).toBe('not measured')
    expect(screen.queryByText('none_measured')).toBeNull()
  })

  it('sorts on issue and toggles the direction', async () => {
    mount(<TrajectoryList filter={{}} />, () => json({ trajectories: [row({ id: 1, issue: 5 }), row({ id: 2, issue: 3 }), row({ id: 3, issue: 9 })] }))
    await screen.findAllByRole('link')
    const issues = (): string[] => bodyRows().map((r) => within(r).getAllByRole('cell')[1].textContent ?? '')
    fireEvent.click(screen.getByRole('button', { name: /issue/i }))
    expect(issues()).toEqual(['3', '5', '9'])
    fireEvent.click(screen.getByRole('button', { name: /issue/i }))
    expect(issues()).toEqual(['9', '5', '3'])
  })

  it('links each row to its trajectory', async () => {
    mount(<TrajectoryList filter={{}} />, () => json({ trajectories: rows }))
    await screen.findByText('not measured')
    const links = screen.getAllByRole('link').map((a) => a.getAttribute('href'))
    expect(links).toEqual(['#telemetry/trajectory/1', '#telemetry/trajectory/2', '#telemetry/trajectory/3'])
    for (const a of screen.getAllByRole('link')) {
      expect(a.className).toContain('underline-offset-2')
      expect(a.className).toContain('hover:decoration-2')
    }
  })

  it('puts the filter and the component select in the call', async () => {
    const f = mount(<TrajectoryList filter={{ repo: 'a/b' }} />, () => json({ trajectories: rows }))
    await screen.findByText('not measured')
    fireEvent.change(screen.getByRole('combobox', { name: /component/i }), { target: { value: 'plan' } })
    await waitFor(() => expect(f.mock.calls.some((c) => String(c[0]) === '/api/telemetry/trajectories?repo=a%2Fb&component=plan')).toBe(true))
  })
})

describe('TrajectoryDetail', () => {
  const detail = {
    id: 7,
    repo: 'a/b',
    issue: 10,
    runs: [{ id: 1, assignment: 'work', outcome: 'ok', started_at: 's', ended_at: null, usage: [{ model: 'opus', tokens: 1200, cost: 1.23456, cost_kind: 'reported' }] }],
    sessions: [{ id: 4, assignment: 'work', branch: 'b', ended_at: null, harness: 'claude', link_basis: 'branch', started_at: 's', usage: [{ model: 'sonnet', tokens: 300, cost: null, cost_kind: '' }] }],
    reviews: [1, 2, 3].map((i) => ({
      id: i,
      component: 'plan',
      finding_count: 1,
      outcome: 'done',
      ran_at: 'x',
      record_path: `rec/${i}.json`,
      text: 'SECRET',
      findings: [{ text: 'SECRET', component: 'plan', decision: 'adopted', key: `K${i}`, record_path: `rec/${i}.json`, severity: 'high' }],
    })),
    findings: [{ component: 'task_review', decision: '', key: 'T1', record_path: '/ledger.md', severity: '' }],
    recoveries: [{ pr: 5, status: 'recovered', merged_at: 'm', items: [{ at: 'a', kind: 'fix', ref: 'r1' }] }],
    events: [],
    questions: { dispatcher: 2, transcript: 3 },
    by_cause: { review: null, work: 5400 },
  }

  it('shows findings of three reviews with record_path and no text', async () => {
    mount(<TrajectoryDetail id={7} />, () => json(detail))
    await screen.findByText('K1')
    expect(screen.getByText('K3')).toBeTruthy()
    expect(screen.getAllByText('rec/2.json').length).toBeGreaterThan(0)
    expect(screen.queryByText(/SECRET/)).toBeNull()
    for (const h of ['Runs', 'Sessions', 'Reviews', 'Recovery', 'Events', 'Time by cause']) {
      expect(screen.getByRole('heading', { name: h })).toBeTruthy()
    }
    expect(screen.getByText('review: not measured')).toBeTruthy()
    expect(screen.getByText('opus: 1200 tokens, cost 1.23 (reported)')).toBeTruthy()
    // by_cause is in seconds.
    expect(screen.getByText('work: 1.5 h')).toBeTruthy()
    expect(screen.getByText('sonnet: 300 tokens, cost not measured')).toBeTruthy()
    const other = screen.getByRole('region', { name: 'Other findings' })
    expect(within(other).getByText(/T1/).closest('li')?.textContent).toBe('task_review · T1 · undecided · /ledger.md')
    expect(screen.getByText(/dispatcher: 2/)).toBeTruthy()
    expect(screen.getByText(/transcript: 3/)).toBeTruthy()
  })

  it('shows Trajectory not found on a 404 and goes back to the overview', async () => {
    window.location.hash = '#telemetry/trajectory/7'
    mount(<TrajectoryDetail id={7} />, () => json({ detail: 'nope' }, 404))
    await screen.findByText('Trajectory not found — go back to the overview and pick another')
    expect(screen.getByRole('button', { name: 'Back to overview' }).className).not.toContain('decoration-1')
    fireEvent.click(screen.getByRole('button', { name: 'Back to overview' }))
    expect(window.location.hash).toBe('#telemetry')
  })
})

describe('TelemetryTab routing', () => {
  it('renders the detail for #telemetry/trajectory/7 and follows hashchange', async () => {
    window.location.hash = '#telemetry/trajectory/7'
    mount(<TelemetryTab />, (url) =>
      url.endsWith('/trajectories/7')
        ? json({ id: 7, repo: 'a/b', issue: 10, runs: null, sessions: null, reviews: null, findings: null, recoveries: null, events: null, questions: { dispatcher: 0, transcript: 0 }, by_cause: {} })
        : json({ trajectories: [], blocks: [], weeks: [], markers: [], options: {} }),
    )
    await screen.findByRole('heading', { name: 'Runs' })
    window.location.hash = '#telemetry'
    window.dispatchEvent(new HashChangeEvent('hashchange'))
    await screen.findByRole('region', { name: 'Trajectories' })
    expect(screen.queryByRole('heading', { name: 'Runs' })).toBeNull()
  })
})
