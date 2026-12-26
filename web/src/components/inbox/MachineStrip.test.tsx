import { QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { newQueryClient, queryKeys } from '@/lib/queries'
import { expectEmptyState } from '@/test/emptyError'
import { roleClass } from '../role'
import { MachineStrip } from './MachineStrip'

const clients: ReturnType<typeof newQueryClient>[] = []

afterEach(() => {
  cleanup()
  clients.splice(0).forEach((c) => c.clear())
  vi.unstubAllGlobals()
})

function renderStrip() {
  const client = newQueryClient()
  clients.push(client)
  render(
    <QueryClientProvider client={client}>
      <MachineStrip />
    </QueryClientProvider>,
  )
  return client
}

const reply = (body: unknown, status = 200) =>
  Promise.resolve(
    new Response(JSON.stringify(body), {
      status,
      headers: { 'Content-Type': status === 200 ? 'application/json' : 'application/problem+json' },
    }),
  )

const never = () => new Promise<Response>(() => {})

// One answer per endpoint of the strip; an endpoint left out never answers (loading).
type Route = () => Promise<Response>
function stub(routes: Partial<Record<'runs' | 'cleanup' | 'faults' | 'failures', Route>>) {
  const byUrl: Record<string, Route | undefined> = {
    '/api/runs': routes.runs,
    '/api/cleanup': routes.cleanup,
    '/api/brake/faults': routes.faults,
    '/api/scheduled/failures': routes.failures,
  }
  vi.stubGlobal(
    'fetch',
    vi.fn().mockImplementation((url: string) => (byUrl[url] ?? never)()),
  )
}

const run = {
  repo: 'o/a',
  issue: 3,
  title: 'A run',
  state: 'open',
  command: '/lighthouse-start-issue',
  trigger: 'board',
  profile: 'software',
  workspace_id: 'ws-3',
  started_at: '2026-11-01T09:00:00Z',
  stand: 'working',
  at: '2026-11-01T09:05:00Z',
  phase: 'build',
  task: 3,
  tasks: 7,
  step: 'build',
}
const deferred = (issue: number, reason: string) => ({ repo: 'o/a', issue, title: `Deferred ${issue}`, reason, at: '2026-11-01T09:05:00Z' })
const openFault = {
  id: 1,
  brake: 'usage',
  node: '',
  node_name: '',
  reason: 'usage not measured',
  started_at: '2026-12-08T10:00:00Z',
  ended_at: '',
  checked_at: '2026-12-08T10:45:00Z',
  stale: false,
}
const recoveredFault = { ...openFault, id: 2, ended_at: '2026-12-08T12:03:00Z' }
const failure = {
  repo: 'o/r',
  schedule: 'nightly',
  slot: '2026-11-18T03:00:00Z',
  reason: 'exit 1',
  ended_at: '2026-11-18T03:10:00Z',
  run_id: 42,
  count: 3,
  seen_at: '',
}
const leftover = { repo: 'o/r', issue: 7, workspace_id: 'ws-7', path: '/w/ws-7', reason: 'merged' }

const runsBody = {
  runs: [run, { ...run, issue: 4 }, { ...run, issue: 5 }, { ...run, issue: 6, state: 'parked' }],
  deferred: [deferred(10, 'usage: 95%'), deferred(11, 'memory'), deferred(12, 'night')],
  workspace_url: '',
  night: '21:00-08:00',
}

function stubAll() {
  stub({
    runs: () => reply(runsBody),
    cleanup: () => reply({ cleanup: [leftover, { ...leftover, workspace_id: 'ws-8' }] }),
    faults: () => reply({ faults: [openFault, recoveredFault] }),
    failures: () => reply({ failures: [failure] }),
  })
}

const waitingRow = (issue: number, on: string, numbers: number[]) => ({ repo: 'o/a', issue, title: `Waiting ${issue}`, on, numbers, at: '2026-11-01T09:05:00Z' })

const LABELS = ['Brake faults', 'Running', 'Parked', 'Queue', 'Night', 'To clean up', 'Scheduled failures']

function strip(): HTMLElement {
  return screen.getByRole('region', { name: /^Machine/ })
}
function buttons(): HTMLElement[] {
  return within(strip()).getAllByRole('button')
}
function button(label: string): HTMLElement {
  return within(strip()).getByRole('button', { name: new RegExp(`${label}$`) })
}
function count(label: string): HTMLElement {
  return button(label).querySelector('[data-count]') as HTMLElement
}
async function settled() {
  await waitFor(() => expect(within(strip()).queryAllByText('unavailable')).toHaveLength(0))
}

describe('MachineStrip waiting on issue', () => {
  const withWaiting = (waiting: unknown) => stub({ runs: () => reply({ ...runsBody, waiting }) })

  it('shows the block between Queue and Night with one line per waiting row', async () => {
    withWaiting([waitingRow(345, 'issue', [401]), waitingRow(346, 'pr', [12])])
    renderStrip()
    await waitFor(() => expect(button('Waiting on issue')).toBeTruthy())
    expect(count('Waiting on issue').textContent).toBe('2')
    const labels = buttons().map((b) => b.textContent?.replace(/^[\d–]+/, ''))
    expect(labels.slice(3, 6)).toEqual(['Queue', 'Waiting on issue', 'Night'])
    fireEvent.click(button('Waiting on issue'))
    const region = screen.getByRole('region', { name: 'Waiting on issue' })
    expect(within(region).getByText('o/a#345').closest('li')?.textContent).toMatch(/Waiting 345.*waits on 401/)
    expect(within(region).getByText('o/a#346').closest('li')?.textContent).toMatch(/waits on PR 12/)
  })

  it('has no block without waiting rows', async () => {
    withWaiting([])
    renderStrip()
    await waitFor(() => expect(count('Queue').textContent).toBe('2'))
    expect(within(strip()).queryByRole('button', { name: /Waiting on issue/ })).toBeNull()
  })

  it('does not count waiting rows in Queue', async () => {
    withWaiting([waitingRow(345, 'issue', [401])])
    renderStrip()
    await waitFor(() => expect(count('Waiting on issue').textContent).toBe('1'))
    expect(count('Queue').textContent).toBe('2')
  })
})

describe('MachineStrip', () => {
  it('shows seven buttons in a fixed order, each with the count of its endpoint', async () => {
    stubAll()
    renderStrip()
    await settled()
    const pairs = buttons().map((b) => [b.textContent?.replace(/^[\d–]+/, ''), b.querySelector('[data-count]')?.textContent])
    expect(pairs).toEqual([
      ['Brake faults', '2'],
      ['Running', '3'],
      ['Parked', '1'],
      ['Queue', '2'],
      ['Night', '1'],
      ['To clean up', '2'],
      ['Scheduled failures', '1'],
    ])
  })

  it('opens nothing by itself', async () => {
    stubAll()
    renderStrip()
    await settled()
    for (const b of buttons()) expect(b.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByRole('region', { name: 'Running runs' })).toBeNull()
    expect(screen.queryByRole('region', { name: 'Brake faults' })).toBeNull()
  })

  it('a click opens the block it controls, a second click closes it', async () => {
    stubAll()
    renderStrip()
    await settled()
    const running = button('Running')
    fireEvent.click(running)
    expect(running.getAttribute('aria-expanded')).toBe('true')
    const controlled = document.getElementById(running.getAttribute('aria-controls') ?? '') as HTMLElement
    expect(controlled).not.toBeNull()
    expect(within(controlled).getByRole('region', { name: 'Running runs' })).toBeTruthy()
    fireEvent.click(running)
    expect(running.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByRole('region', { name: 'Running runs' })).toBeNull()
  })

  it.each([
    ['Brake faults', 'Brake faults'],
    ['Parked', 'Parked runs'],
    ['Queue', 'Queue'],
    ['Night', 'Night'],
    ['To clean up', 'Workspaces to clean up'],
    ['Scheduled failures', 'Failed scheduled runs'],
  ])('the button %s opens the region %s', async (label, region) => {
    stubAll()
    renderStrip()
    await settled()
    fireEvent.click(button(label))
    const controlled = document.getElementById(button(label).getAttribute('aria-controls') ?? '') as HTMLElement
    expect(within(controlled).getByRole('region', { name: region })).toBeTruthy()
  })

  it('an open block keeps its state when the strip renders again', async () => {
    let faults = [recoveredFault]
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) => {
        if (url === '/api/brake/faults') return reply({ faults })
        if (url === '/api/brake/seen') return reply({ detail: 'still open' }, 422)
        return never()
      }),
    )
    const client = renderStrip()
    await waitFor(() => expect(count('Brake faults').textContent).toBe('1'))
    fireEvent.click(button('Brake faults'))
    const region = screen.getByRole('region', { name: 'Brake faults' })
    fireEvent.click(within(region).getByRole('button', { name: 'Mark seen' }))
    expect((await within(region).findByRole('alert')).textContent).toBe('Mark seen failed: still open — try again')
    // A new answer renders the strip again; the open panel must not remount and lose its alert.
    faults = [recoveredFault, { ...recoveredFault, id: 9 }]
    await act(() => client.refetchQueries({ queryKey: queryKeys.brakeFaults }))
    await waitFor(() => expect(count('Brake faults').textContent).toBe('2'))
    expect(screen.getByRole('region', { name: 'Brake faults' })).toBe(region)
    expect(within(region).getByRole('alert').textContent).toBe('Mark seen failed: still open — try again')
  })

  it('opening another block closes the first', async () => {
    stubAll()
    renderStrip()
    await settled()
    fireEvent.click(button('Running'))
    fireEvent.click(button('Queue'))
    expect(button('Running').getAttribute('aria-expanded')).toBe('false')
    expect(button('Queue').getAttribute('aria-expanded')).toBe('true')
    expect(screen.queryByRole('region', { name: 'Running runs' })).toBeNull()
    expect(screen.getByRole('region', { name: 'Queue' })).toBeTruthy()
  })

  it('while loading every count is a neutral dash with unavailable, never 0', () => {
    stub({})
    renderStrip()
    for (const label of LABELS) {
      const c = count(label)
      expect(c.textContent).toBe('–unavailable')
      expect(within(c).getByText('–').getAttribute('aria-hidden')).toBe('true')
      expect(within(c).getByText('unavailable').className).toContain('sr-only')
      expect(button(label).getAttribute('data-role')).toBe('neutral')
      expect(c.className).toContain(roleClass('neutral'))
    }
  })

  it('a failed endpoint gives a dash in the error role; the others keep their count, 0 included', async () => {
    stub({
      runs: () => reply({ detail: 'db closed' }, 500),
      cleanup: () => reply({ cleanup: [] }),
      faults: () => reply({ faults: [] }),
      failures: () => reply({ detail: 'boom' }, 500),
    })
    renderStrip()
    await waitFor(() => expect(button('Scheduled failures').getAttribute('data-role')).toBe('error'))
    await waitFor(() => expect(button('Running').getAttribute('data-role')).toBe('error'))
    for (const label of ['Running', 'Parked', 'Queue', 'Night', 'Scheduled failures']) {
      expect(count(label).textContent).toBe('–unavailable')
      expect(button(label).getAttribute('data-role')).toBe('error')
      expect(count(label).className).toContain(roleClass('error'))
    }
    for (const label of ['Brake faults', 'To clean up']) {
      expect(count(label).textContent).toBe('0')
      expect(button(label).getAttribute('data-role')).toBe('neutral')
    }
  })

  it('a refetch that fails turns a known count into a dash, not the stale count', async () => {
    let runsStatus = 200
    stub({ runs: () => (runsStatus === 200 ? reply(runsBody) : reply({ detail: 'db closed' }, 500)) })
    const client = renderStrip()
    await waitFor(() => expect(count('Running').textContent).toBe('3'))
    runsStatus = 500
    await act(() => client.refetchQueries({ queryKey: queryKeys.runs }))
    await waitFor(() => expect(count('Running').textContent).toBe('–unavailable'))
    expect(button('Running').getAttribute('data-role')).toBe('error')
  })

  it('Brake faults takes the error role for an open fault, not for recovered ones only', async () => {
    stub({ runs: () => reply(runsBody), faults: () => reply({ faults: [recoveredFault] }), failures: () => reply({ failures: [failure] }) })
    renderStrip()
    await waitFor(() => expect(count('Brake faults').textContent).toBe('1'))
    expect(button('Brake faults').getAttribute('data-role')).toBe('neutral')
    expect(button('Scheduled failures').getAttribute('data-role')).toBe('error')
    expect(count('Scheduled failures').className).toContain(roleClass('error'))

    cleanup()
    stub({ faults: () => reply({ faults: [openFault] }) })
    renderStrip()
    await waitFor(() => expect(count('Brake faults').textContent).toBe('1'))
    expect(button('Brake faults').getAttribute('data-role')).toBe('error')
    expect(count('Brake faults').className).toContain(roleClass('error'))
  })

  it.each([
    ['Brake faults', 'Brake faults', 'faults', { faults: [] }, /No brake faults\./, /appears here/],
    ['Scheduled failures', 'Failed scheduled runs', 'failures', { failures: [] }, /No failed scheduled runs\./, /appears here/],
  ] as const)('%s opened at zero shows an empty state', async (label, region, route, body, what, next) => {
    stub({ [route]: () => reply(body) })
    renderStrip()
    await waitFor(() => expect(count(label).textContent).toBe('0'))
    fireEvent.click(button(label))
    expectEmptyState(screen.getByRole('region', { name: region }), { what, next })
  })

  it.each([
    ['Brake faults', 'Brake faults'],
    ['Scheduled failures', 'Failed scheduled runs'],
  ])('%s opened while loading shows the loading state', (label, region) => {
    stub({})
    renderStrip()
    fireEvent.click(button(label))
    expect(within(screen.getByRole('region', { name: region })).getByText('Loading…')).toBeTruthy()
  })

  it('[UI-27] the heading shows the age of the newest tick from runs, outside any live region', async () => {
    const ago = (ms: number) => new Date(Date.now() - ms - 30_000).toISOString()
    stub({
      runs: () =>
        reply({
          runs: [{ ...run, at: ago(10 * 60_000) }],
          deferred: [{ ...deferred(9, 'usage'), at: ago(2 * 60_000) }],
        }),
    })
    renderStrip()
    expect(screen.getByRole('heading', { name: 'Machine' })).toBeTruthy()
    const tick = await screen.findByText('tick 2 min ago')
    expect(tick.closest('[aria-live]')).toBeNull()
    expect(tick.closest('[role="status"]')).toBeNull()
  })
  it('shows no tick when runs and deferred starts are empty', async () => {
    stub({ runs: () => reply({ runs: [], deferred: [] }) })
    const client = renderStrip()
    await waitFor(() => expect(client.getQueryState(queryKeys.runs)?.status).toBe('success'))
    expect(screen.getByRole('heading', { name: 'Machine' })).toBeTruthy()
    expect(screen.queryByText(/tick/)).toBeNull()
  })

  it('a failed runs read keeps the heading and drops the tick, also after an earlier success', async () => {
    const at = new Date(Date.now() - 150_000).toISOString()
    let res = () => reply({ runs: [{ ...run, at }], deferred: [] })
    stub({ runs: () => res() })
    const client = renderStrip()
    await screen.findByText('tick 2 min ago')
    res = () => reply({ title: 'boom' }, 500)
    await act(() => client.refetchQueries({ queryKey: queryKeys.runs }))
    await waitFor(() => expect(client.getQueryState(queryKeys.runs)?.status).toBe('error'))
    expect(screen.getByRole('heading', { name: 'Machine' })).toBeTruthy()
    expect(screen.queryByText(/tick/)).toBeNull()
  })
})
