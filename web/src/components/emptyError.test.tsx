import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import type { ReactElement } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from '@/App'
import { newQueryClient, queryKeys } from '@/lib/queries'
import { expectEmptyState, expectErrorState } from '@/test/emptyError'
import { BrakeFaults } from './BrakeFaults'
import { CleanupList } from './CleanupList'
import { Stacks } from './inbox/Stacks'
import { NightBlock, ParkedBlock, QueueBlock, RunningBlock } from './RunBlocks'
import { ScheduledFailures } from './ScheduledFailures'
import { TabErrorBoundary } from './TabErrorBoundary'
import { UsagePanel } from './UsagePanel'

const INBOX = '/api/inbox'

// UI-16 per panel and tab: the empty case and the error case each name the thing and the next step.

const EMPTY: Record<string, unknown> = {
  '/api/inbox': { needs_action: [], needs_session: [], sources: [{ slug: 'o/r', state: 'ready', refreshing: false }] },
  '/api/questions': { questions: [] },
  '/api/returned': { returned: [] },
  '/api/cleanup': { cleanup: [] },
  '/api/runs': { runs: [], deferred: [], workspace_url: '', night: '21:00-08:00' },
  '/api/scheduled/failures': { failures: [] },
  '/api/brake/faults': { faults: [] },
  '/api/priorities': { repos: [], runs: [] },
  '/api/telemetry/components': { blocks: [], options: {} },
  '/api/telemetry/timeline': { weeks: [], markers: [] },
  '/api/telemetry/trajectories': { trajectories: [] },
  '/api/telemetry/coverage': { lines: [], not_migrated: false },
}

const reply = (body: unknown, status = 200) =>
  Promise.resolve(
    new Response(JSON.stringify(body), {
      status,
      headers: { 'Content-Type': status === 200 ? 'application/json' : 'application/problem+json' },
    }),
  )

const stubEmpty = () =>
  vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string) => (url in EMPTY ? reply(EMPTY[url]) : new Promise<Response>(() => {}))))
// One repo without issues or milestones: Priorities has data but every view is empty.
const stubOneRepo = () =>
  vi.stubGlobal(
    'fetch',
    vi.fn().mockImplementation((url: string) =>
      url.startsWith('/api/priorities')
        ? reply({ repos: [{ slug: 'a/x', issues: [], milestones: [] }], runs: [], sources: [{ slug: 'a/x', state: 'ready', refreshing: false }] })
        : new Promise<Response>(() => {}),
    ),
  )
const stubStatus = (status: number, detail = 'db closed') =>
  vi.stubGlobal('fetch', vi.fn().mockImplementation(() => reply({ detail }, status)))
const stubOffline = () => vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))

let client: ReturnType<typeof newQueryClient> | undefined
beforeEach(() => {
  window.location.hash = ''
})
afterEach(() => {
  cleanup()
  client?.clear()
  client = undefined
  vi.unstubAllGlobals()
  window.history.replaceState(null, '', '/')
})

function renderWith(ui: ReactElement) {
  client = newQueryClient()
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
}

const region = (name: string) => screen.getByRole('region', { name })

const NEXT_RETRY = /reload/i
const FORGE = { what: /Forge unreachable: db closed/, next: NEXT_RETRY }

describe('empty state per panel [UI-16]', () => {
  const cases: [string, ReactElement, string, RegExp, RegExp][] = [
    ['CleanupList', <CleanupList />, 'Leftover workspaces', /No leftover workspaces/, /leaves its workspace behind appears here/],
    ['RunningBlock', <RunningBlock />, 'Running runs', /No running runs/, /once the controller starts one/],
    ['ParkedBlock', <ParkedBlock />, 'Parked runs', /No parked runs/, /usage brake or lighthouse pause stops it/],
    ['QueueBlock', <QueueBlock />, 'Queue', /Nothing in the queue/, /issue appears here when a brake holds it back/],
    ['NightBlock', <NightBlock />, 'Night', /Nothing waiting for the night/, /handed off to the night window/],
  ]
  it.each(cases)('%s', async (_n, ui, name, what, next) => {
    stubEmpty()
    renderWith(ui)
    await waitFor(() => expect(within(region(name)).queryByText('Loading…')).toBeNull())
    expectEmptyState(region(name), { what, next })
  })

  it('BrakeFaults and ScheduledFailures render no block when there is nothing to report', async () => {
    stubEmpty()
    renderWith(
      <>
        <BrakeFaults />
        <ScheduledFailures />
      </>,
    )
    // Both components return null while loading: wait until each query has its (empty) data.
    await waitFor(() => {
      expect(client?.getQueryState(queryKeys.brakeFaults)?.status).toBe('success')
      expect(client?.getQueryState(queryKeys.scheduledFailures)?.status).toBe('success')
    })
    expect(screen.queryByRole('region')).toBeNull()
  })
})

describe('error state per panel [UI-16]', () => {
  const cases: [string, ReactElement, string, { what: RegExp; next: RegExp }][] = [
    ['UsagePanel', <UsagePanel />, 'Usage', FORGE],
    ['CleanupList', <CleanupList />, 'Leftover workspaces', { what: /Leftover workspaces unavailable: db closed/, next: NEXT_RETRY }],
    ['RunningBlock', <RunningBlock />, 'Running runs', { what: /Runs unavailable: db closed/, next: NEXT_RETRY }],
    ['QueueBlock', <QueueBlock />, 'Queue', { what: /Runs unavailable/, next: NEXT_RETRY }],
    ['NightBlock', <NightBlock />, 'Night', { what: /Runs unavailable/, next: NEXT_RETRY }],
    ['ParkedBlock', <ParkedBlock />, 'Parked runs', { what: /Runs unavailable/, next: NEXT_RETRY }],
    ['BrakeFaults', <BrakeFaults />, 'Brake faults', { what: /Brake faults unavailable: db closed/, next: NEXT_RETRY }],
    ['ScheduledFailures', <ScheduledFailures />, 'Failed jobs', { what: /Failed jobs unavailable: db closed/, next: NEXT_RETRY }],
  ]
  it.each(cases)('%s', async (_n, ui, name, text) => {
    stubStatus(500)
    renderWith(ui)
    await screen.findByRole('alert')
    expectErrorState(region(name), text)
  })

  it('a missing forge token names the setting to change', async () => {
    stubStatus(503)
    renderWith(<Stacks />)
    await waitFor(() => expect(screen.getAllByRole('alert')).toHaveLength(2))
    for (const name of ['Needs action now', 'Needs session now']) {
      expectErrorState(region(name), { what: /Forge not configured/, next: /set GH_TOKEN/ })
    }
  })

  it('an unreachable server says to start it', async () => {
    stubOffline()
    renderWith(<Stacks />)
    await waitFor(() => expect(screen.getAllByRole('alert')).toHaveLength(2))
    for (const name of ['Needs action now', 'Needs session now']) {
      expectErrorState(region(name), { what: /Server unreachable/, next: /lighthouse serve/ })
    }
  })
})

describe('tabs [UI-16]', () => {
  function renderApp(hash: string) {
    window.location.hash = hash
    return renderWith(<App />)
  }

  it('Inbox: the landing renders the Inbox region', async () => {
    stubEmpty()
    renderApp('')
    expect(await screen.findByRole('region', { name: 'Inbox' })).toBeTruthy()
  })

  it('Inbox: empty stacks say what and the next step', async () => {
    stubEmpty()
    renderApp('')
    await screen.findByText('Nothing needs your action.')
    expectEmptyState(region('Needs action now'), { what: /Nothing needs your action/, next: /open question .* appears here/ })
    expectEmptyState(region('Needs session now'), { what: /Nothing needs a session/, next: /session with you appears here/ })
  })

  it('Inbox: an empty stack with blocked issues says how many and when they show', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) =>
        url === INBOX
          ? reply({ ...(EMPTY[INBOX] as object), needs_action_blocked: 4 })
          : url in EMPTY ? reply(EMPTY[url]) : new Promise<Response>(() => {}),
      ),
    )
    renderApp('')
    await screen.findByText('4 verborgen door een blokkade')
    expectEmptyState(region('Needs action now'), { what: /4 verborgen door een blokkade/, next: /blockade/ })
    expect(region('Needs action now').textContent).not.toMatch(/Nothing needs/)
  })

  it('Inbox: an error names the cause and the next step in both stacks', async () => {
    stubStatus(500)
    renderApp('')
    await within(await screen.findByRole('region', { name: 'Needs action now' })).findByRole('alert')
    expectErrorState(region('Needs action now'), FORGE)
    expectErrorState(region('Needs session now'), FORGE)
  })

  it('Inbox: a failed planning read alone is an error, never an empty stack', async () => {
    // The server fails the whole inbox when only the planning read fails; every other endpoint is empty.
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) =>
        url === '/api/inbox' ? reply({ detail: 'inbox: planning: rate limited' }, 502) : url in EMPTY ? reply(EMPTY[url]) : new Promise<Response>(() => {}),
      ),
    )
    renderApp('')
    await within(await screen.findByRole('region', { name: 'Needs session now' })).findByRole('alert')
    for (const name of ['Needs action now', 'Needs session now']) {
      expectErrorState(region(name), { what: /Forge unreachable: inbox: planning: rate limited/, next: NEXT_RETRY })
      expect(region(name).textContent).not.toMatch(/Nothing needs/)
    }
  })

  it('Priorities: empty says which config to set', async () => {
    stubEmpty()
    renderApp('#priorities')
    await screen.findByText(/No repos configured/)
    expectEmptyState(region('Priorities'), { what: /No repos configured/, next: /\[dispatch\] in host\.toml/ })
  })

  it('Priorities: a term without hits says what is not found and links to the forge search per repo', async () => {
    window.history.replaceState(null, '', '/?pq=a%26b%20c')
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) =>
        url.startsWith('/api/priorities')
          ? reply({
              repos: [
                { slug: 'a/x', search_url: 'https://forge/a/x/issues?q={q}', issues: [], milestones: [] },
                { slug: 'a/y', search_url: '', issues: [], milestones: [] },
              ],
              runs: [],
              sources: [
                { slug: 'a/x', state: 'ready', refreshing: false },
                { slug: 'a/y', state: 'ready', refreshing: false },
              ],
            })
          : new Promise<Response>(() => {}),
      ),
    )
    renderApp('#priorities')
    await screen.findByText(/Nothing found for/)
    const panel = region('Priorities')
    expectEmptyState(panel, { what: /Nothing found for "a&b c" in a\/x, a\/y/, next: /Closed issues and repos switched off are not searched/ })
    const links = within(panel).getAllByRole('link', { name: /on the forge/ })
    expect(links.map((a) => a.getAttribute('href'))).toEqual(['https://forge/a/x/issues?q=a%26b%20c'])
    expect(links[0]?.getAttribute('target')).toBe('_blank')
    expect(links[0]?.getAttribute('rel')).toBe('noopener noreferrer')
  })

  it('Priorities: an error names the cause and the next step', async () => {
    stubStatus(502)
    renderApp('#priorities')
    await within(await screen.findByRole('region', { name: 'Priorities' })).findByRole('alert')
    expectErrorState(region('Priorities'), FORGE)
  })

  it('Telemetry: empty sections say what belongs there and the next step', async () => {
    stubEmpty()
    renderApp('#telemetry')
    await screen.findByText('No trajectories')
    await screen.findByText('No coverage lines')
    await screen.findByText(/No data yet/)
    await screen.findByText('No comparisons yet')
    for (const [name, what, next] of [
      ['Components', /No comparisons yet/, /Comparisons appear here once trajectories are recorded/],
      ['Trajectories', /No trajectories/, /Trajectories appear here once a run has been recorded/],
      ['Timeline', /No data yet/, /Weeks appear here after the first recorded run/],
      ['Coverage', /No coverage lines/, /run `lighthouse telemetry collect`/],
    ] as const) {
      expectEmptyState(screen.getByRole('region', { name }), { what, next })
    }
  })

  it('Telemetry: errors name the cause and the next step', async () => {
    stubStatus(500)
    renderApp('#telemetry')
    await within(await screen.findByRole('region', { name: 'Trajectories' })).findByRole('alert')
    for (const name of ['Components', 'Timeline', 'Trajectories', 'Coverage']) {
      expectErrorState(await screen.findByRole('region', { name }), FORGE)
    }
  })

  it('Priorities: no repo selected says how to pick one', async () => {
    stubOneRepo()
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'status' }))
    localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['a/x'] }))
    renderApp('#priorities')
    await screen.findByText('No repo selected.')
    expectEmptyState(region('Priorities'), { what: /No repo selected/, next: /Pick a repo in the toolbar/ })
    localStorage.clear()
  })

  it.each([
    ['deps', /No open issues in view/, /Open an issue on the forge, or widen the repo or milestone filter/],
    ['milestones', /No open milestones/, /Create a milestone on the forge/],
    ['status', /No issues\./, /by setting its status on the board/],
  ])('Priorities: the empty %s view says what belongs there and the next step', async (view, what, next) => {
    stubOneRepo()
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ view }))
    renderApp('#priorities')
    await screen.findByTestId(`view-${view}`)
    expectEmptyState(screen.getByTestId(`view-${view}`), { what, next })
    localStorage.clear()
  })

  it('Header: an unreachable API says to start serve and reload', async () => {
    stubOffline()
    renderApp('')
    const alert = (await screen.findAllByRole('alert')).find((a) => /API unreachable/.test(a.textContent ?? ''))
    expect(alert?.textContent).toMatch(/start `lighthouse serve` again, then reload the page/)
  })

  it('Telemetry: a missing trajectory says where to go', async () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => reply({ detail: 'not found' }, 404)))
    renderApp('#telemetry/trajectory/5')
    const alert = await screen.findByText(/Trajectory not found/)
    expect(alert.textContent).toMatch(/Trajectory not found — go back to the overview/)
  })

  it.each([
    ['BrakeFaults', <BrakeFaults />, '/api/brake/seen', { faults: [{ id: 1, started_at: '2026-11-01T09:00:00Z', ended_at: '2026-11-01T10:00:00Z', reason: 'r', repo: 'o/a', recovered: true, seen: false }] }],
    ['ScheduledFailures', <ScheduledFailures />, '/api/scheduled/seen', { failures: [{ repo: 'o/a', schedule: 's', slot: '1', reason: 'r', count: 1, seen_at: '', ended_at: '2026-11-01T10:00:00Z' }] }],
  ])('%s: a failed Mark seen says to try again', async (_n, ui, seenUrl, list) => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) => (url === seenUrl ? reply({ detail: 'still open' }, 422) : reply(list))),
    )
    renderWith(ui)
    fireEvent.click(await screen.findByRole('button', { name: 'Mark seen' }))
    const alert = await screen.findByRole('alert')
    expectErrorState(alert.parentElement as HTMLElement, { what: /Mark seen failed: still open/, next: /try again/ })
  })

  it('a tab that throws shows the cause and says what to do', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const Bomb = (): never => {
      throw new Error('kapot')
    }
    render(
      <TabErrorBoundary>
        <Bomb />
      </TabErrorBoundary>,
    )
    expectErrorState(document.body, { what: /kapot/, next: /Reload the page/ })
    vi.restoreAllMocks()
  })
})
