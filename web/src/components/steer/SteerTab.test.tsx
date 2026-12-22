// Class: pure-logic (the render of a SteerReport). At risk: what a row shows for not measured, a
// base component, a machine that never sent, a machine without lines, a stale machine, the count
// of another machine while the stand here is on, the entries expansion, and the not-installed and
// unavailable states, and a repo switch that drops an unsaved setting without asking.
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { SteerReport, SteerRow } from '@/api/lighthouse'
import { newQueryClient } from '@/lib/queries'
import { HOST_ROWS, settings } from '@/test/settings'
import { SteerTab } from './SteerTab'

let client: QueryClient | undefined

afterEach(() => {
  cleanup()
  client?.clear()
  client = undefined
  vi.unstubAllGlobals()
})

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': status === 200 ? 'application/json' : 'application/problem+json' },
  })
}

const HOUR = 3600_000
const DAY = 24 * HOUR

function ago(ms: number): string {
  return new Date(Date.now() - ms).toISOString()
}

function row(over: Partial<SteerRow> & { name: string }): SteerRow {
  return {
    kind: 'component',
    stand: 'on',
    log: [],
    catches: null,
    prevents: '',
    entries: [],
    entries_total: 0,
    ...over,
  }
}

function report(over: Partial<SteerReport> = {}): SteerReport {
  return {
    repo: 'o/a',
    level: 'standard',
    level_source: 'installed',
    installed: true,
    scope: 'hub',
    hub: '',
    machines: [
      { name: 'beelink', own: true, last_sent: null, stale: false },
      { name: 'laptop', own: false, last_sent: ago(2 * HOUR + 60_000), stale: false },
      { name: 'mac', own: false, last_sent: ago(9 * DAY + HOUR), stale: true },
      { name: 'ghost', own: false, last_sent: null, stale: false },
    ],
    notes: ['a note under the table'],
    rows: [
      row({
        name: 'md-link-check',
        stand: 'log',
        log: [
          { machine: 'beelink', count: 9 },
          { machine: 'laptop', count: null },
          { machine: 'mac', count: 5 },
        ],
        prevents: 'Dead or absolute links in docs.',
        entries: [
          { machine: 'mac', component: 'md-link-check', at: '2026-12-02T10:00:00Z', line: 'dead link in README.md' },
          { machine: 'beelink', component: 'md-link-check', at: '2026-12-01T10:00:00Z', line: 'absolute link in a.md' },
        ],
        entries_total: 14,
      }),
      row({
        name: 'commit-test-gate',
        stand: 'on',
        log: [
          { machine: 'beelink', count: null },
          { machine: 'laptop', count: 7 },
          { machine: 'mac', count: null },
        ],
        entries_total: 7,
      }),
      row({ name: 'labels', kind: 'flag', stand: 'true', log: [] }),
      row({ name: 'run.sh', kind: 'base', stand: 'base', log: [], prevents: 'A hook that cannot run.' }),
    ],
    ...over,
  }
}

function stub(opts: { repos?: unknown; steer?: unknown; settings?: unknown } = {}) {
  const fetchMock = vi.fn().mockImplementation((url: string) => {
    if (url.startsWith('/api/levels/repos')) {
      return Promise.resolve(json(opts.repos ?? { repos: [{ repo: 'o/a', available: true, reason: '' }] }))
    }
    if (url.startsWith('/api/settings')) return Promise.resolve(json(opts.settings ?? settings()))
    if (url.startsWith('/api/steer')) {
      return Promise.resolve(json(opts.steer ?? { available: true, reason: '', repo: 'o/a', report: report() }))
    }
    return Promise.resolve(json({ detail: `unexpected ${url}` }, 404))
  })
  vi.stubGlobal('fetch', fetchMock)
  client = newQueryClient()
  render(
    <QueryClientProvider client={client}>
      <SteerTab />
    </QueryClientProvider>,
  )
  return fetchMock
}

async function rowOf(name: string): Promise<HTMLElement> {
  const table = await screen.findByRole('table', { name: 'Components' })
  return within(table).getByRole('rowheader', { name }).closest('tr') as HTMLElement
}

function cell(tr: HTMLElement, column: number): HTMLElement {
  return tr.querySelectorAll('th, td')[column] as HTMLElement
}

const LOG = 2
const CATCHES = 3
const PREVENTS = 4

describe('SteerTab', () => {
  it('asks the steer route for the chosen repo', async () => {
    const fetchMock = stub()
    await rowOf('md-link-check')
    expect(fetchMock.mock.calls.map(([u]) => String(u))).toContain('/api/steer?repo=o%2Fa')
  })

  it('shows not measured and never 0', async () => {
    stub()
    for (const name of ['md-link-check', 'commit-test-gate', 'labels']) {
      expect(cell(await rowOf(name), CATCHES).textContent).toBe('not measured')
    }
    const table = screen.getByRole('table', { name: 'Components' })
    for (const c of within(table).getAllByRole('cell')) expect(c.textContent).not.toMatch(/(^|\s)0(\s|$)/)
  })

  it('shows the number of a measured catch', async () => {
    stub({ steer: { available: true, reason: '', repo: 'o/a', report: report({ rows: [row({ name: 'x', catches: 3 })] }) } })
    expect(cell(await rowOf('x'), CATCHES).textContent).toBe('3')
  })

  it('shows — for Catches of a base component, with its Prevents', async () => {
    stub()
    const tr = await rowOf('run.sh')
    expect(cell(tr, CATCHES).textContent).toBe('—')
    expect(cell(tr, PREVENTS).textContent).toBe('A hook that cannot run.')
  })

  it('shows — in Log when no machine sent lines and the stand is not log', async () => {
    stub()
    expect(cell(await rowOf('labels'), LOG).textContent).toBe('—')
  })

  it('shows — in Log when every machine has no lines for the component and the stand is not log', async () => {
    const log = [
      { machine: 'beelink', count: null },
      { machine: 'laptop', count: null },
    ]
    stub({ steer: { available: true, reason: '', repo: 'o/a', report: report({ rows: [row({ name: 'x', log }), row({ name: 'y', stand: 'log', log })] }) } })
    expect(cell(await rowOf('x'), LOG).textContent).toBe('—')
    const lines = within(cell(await rowOf('y'), LOG)).getAllByRole('listitem').map((li) => li.textContent)
    expect(lines).toEqual(['log (here)', 'beelink no lines', 'laptop no lines'])
  })

  it('shows never sent for a machine without last sent that is not this one', async () => {
    stub()
    const machines = await screen.findByRole('list', { name: 'Machines' })
    const items = within(machines).getAllByRole('listitem').map((li) => li.textContent)
    expect(items).toContain('ghost · never sent')
    expect(items).toContain('beelink · this machine')
    expect(items).toContain('laptop · last sent 2h ago')
  })

  it('shows no lines for a machine without lines for the component', async () => {
    stub()
    const lines = within(cell(await rowOf('md-link-check'), LOG)).getAllByRole('listitem').map((li) => li.textContent)
    expect(lines).toContain('laptop no lines')
  })

  it('marks a stale machine with ⚠ and its age', async () => {
    stub()
    const lines = within(cell(await rowOf('md-link-check'), LOG)).getAllByRole('listitem').map((li) => li.textContent)
    expect(lines).toContain('mac 5 · last sent 9 days ago ⚠')
    expect(lines).toContain('beelink 9')
    const fresh = within(cell(await rowOf('commit-test-gate'), LOG)).getAllByRole('listitem').map((li) => li.textContent)
    expect(fresh).toContain('laptop 7 · last sent 2h ago')
  })

  it('shows the count of a machine while the stand here is on', async () => {
    stub()
    const lines = within(cell(await rowOf('commit-test-gate'), LOG)).getAllByRole('listitem').map((li) => li.textContent)
    expect(lines[0]).toBe('on (here)')
    expect(lines).toContain('laptop 7 · last sent 2h ago')
  })

  it('expands the entries of a row', async () => {
    stub()
    const tr = await rowOf('md-link-check')
    const button = within(tr).getByRole('button', { name: '▸ show 14 entries' })
    expect(button.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByText('dead link in README.md')).toBeNull()
    fireEvent.click(button)
    expect(button.getAttribute('aria-expanded')).toBe('true')
    const entries = screen.getByRole('table', { name: 'Entries of md-link-check' })
    const first = within(entries).getAllByRole('row')[1]
    expect(within(first).getByText('mac')).toBeTruthy()
    expect(within(first).getByText('md-link-check')).toBeTruthy()
    expect(within(first).getByText('dead link in README.md')).toBeTruthy()
    expect(within(first).getByText('2026-12-02T10:00:00Z')).toBeTruthy()
    expect(screen.getByText('Newest 2 of 14')).toBeTruthy()
    fireEvent.click(button)
    expect(button.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByText('dead link in README.md')).toBeNull()
  })

  it('has no entries button on a row without entries', async () => {
    stub()
    expect(within(await rowOf('labels')).queryByRole('button')).toBeNull()
  })

  it('shows the notes under the table', async () => {
    stub()
    expect(await screen.findByText('a note under the table')).toBeTruthy()
  })

  it('shows the level line', async () => {
    stub()
    expect(await screen.findByText('Level standard')).toBeTruthy()
  })

  it('shows not installed', async () => {
    stub({ steer: { available: true, reason: '', repo: 'o/a', report: report({ installed: false, rows: [] }) } })
    expect(await screen.findByText('No level installed in o/a')).toBeTruthy()
    expect(screen.queryByRole('table', { name: 'Components' })).toBeNull()
  })

  it('shows the reason when steer is unavailable', async () => {
    stub({ steer: { available: false, reason: 'no checkout for o/a', repo: 'o/a', report: null } })
    expect(await screen.findByText('no checkout for o/a')).toBeTruthy()
  })

  it('says so when steer is available without a report', async () => {
    stub({ steer: { available: true, reason: '', repo: 'o/a', report: null } })
    expect(await screen.findByText('No report for o/a')).toBeTruthy()
  })

  it('gives a flag and a component of the same name their own entries id', async () => {
    const entry = { machine: 'beelink', component: 'x', at: '2026-12-02T10:00:00Z', line: 'l' }
    const rows = [
      row({ name: 'x', log: [{ machine: 'beelink', count: 1 }], entries: [entry], entries_total: 1 }),
      row({ name: 'x', kind: 'flag', stand: 'true', log: [{ machine: 'beelink', count: 1 }], entries: [entry], entries_total: 1 }),
    ]
    stub({ steer: { available: true, reason: '', repo: 'o/a', report: report({ rows }) } })
    const buttons = await screen.findAllByRole('button', { name: '▸ show 1 entry' })
    for (const b of buttons) fireEvent.click(b)
    const ids = buttons.map((b) => b.getAttribute('aria-controls'))
    expect(new Set(ids).size).toBe(2)
    for (const id of ids) expect(document.querySelectorAll(`[id="${id}"]`).length).toBe(1)
  })

  it('shows the reason of an unavailable repo', async () => {
    stub({ repos: { repos: [{ repo: 'o/a', available: false, reason: 'not a checkout' }] } })
    expect(await screen.findByText('not a checkout')).toBeTruthy()
  })

  it('says when no repo is configured', async () => {
    stub({ repos: { repos: [] } })
    expect(await screen.findByText('No repo configured')).toBeTruthy()
  })

  it('shows the detail and reload step on an ApiError', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ detail: 'db closed' }, 500)))
    client = newQueryClient()
    render(
      <QueryClientProvider client={client}>
        <SteerTab />
      </QueryClientProvider>,
    )
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toBe('Steer unavailable: db closed — reload the page to retry')
  })

  it('shows the settings of the chosen repo below the components', async () => {
    const fetchMock = stub()
    expect(await screen.findByRole('heading', { name: 'Settings — o/a' })).toBeTruthy()
    expect(fetchMock.mock.calls.map(([u]) => String(u))).toContain('/api/settings?repo=o%2Fa')
  })

  it('asks before another repo drops an unsaved setting, and a refusal keeps repo and value', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    stub({ repos: { repos: [{ repo: 'o/a', available: true, reason: '' }, { repo: 'o/b', available: true, reason: '' }] } })
    const slots = (await screen.findByRole('rowheader', { name: 'dispatch.slots' })).closest('tbody') as HTMLElement
    fireEvent.click(within(slots).getByRole('button', { name: 'Edit dispatch.slots' }))
    fireEvent.change(within(slots).getByRole('spinbutton', { name: 'dispatch.slots' }), { target: { value: '3' } })
    const picker = screen.getByRole('combobox', { name: 'Repo' }) as HTMLSelectElement
    fireEvent.change(picker, { target: { value: 'o/b' } })
    expect(confirm).toHaveBeenCalledTimes(1)
    expect(picker.value).toBe('o/a')
    expect(screen.getByRole('heading', { name: 'Settings — o/a' })).toBeTruthy()
    expect((screen.getByRole('spinbutton', { name: 'dispatch.slots' }) as HTMLInputElement).value).toBe('3')
    confirm.mockReturnValue(true)
    fireEvent.change(picker, { target: { value: 'o/b' } })
    expect(await screen.findByRole('heading', { name: 'Settings — o/b' })).toBeTruthy()
    confirm.mockRestore()
  })

  it('switches repo without asking when nothing is edited', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    stub({ repos: { repos: [{ repo: 'o/a', available: true, reason: '' }, { repo: 'o/b', available: true, reason: '' }] } })
    await screen.findByRole('heading', { name: 'Settings — o/a' })
    fireEvent.change(screen.getByRole('combobox', { name: 'Repo' }), { target: { value: 'o/b' } })
    expect(await screen.findByRole('heading', { name: 'Settings — o/b' })).toBeTruthy()
    expect(confirm).not.toHaveBeenCalled()
    confirm.mockRestore()
  })

  it('shows host.toml and the reason for an unavailable repo', async () => {
    stub({
      repos: { repos: [{ repo: 'o/a', available: false, reason: 'not a checkout' }] },
      settings: settings({ available: false, reason: 'o/a has no checkout on this machine', rows: HOST_ROWS }),
    })
    expect(await screen.findByText('o/a has no checkout on this machine')).toBeTruthy()
    expect(screen.getByRole('table', { name: 'Layer: host.toml (this machine)' })).toBeTruthy()
  })
})
