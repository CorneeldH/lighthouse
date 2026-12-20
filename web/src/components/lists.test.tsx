import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { splitDeferred } from '@/lib/deferred'
import { newQueryClient, queryKeys } from '@/lib/queries'
import { CleanupList } from './CleanupList'
import { QuestionList } from './QuestionList'
import { Summary } from './Summary'
import { LINK_CLASS } from './linkClass'
import { roleClass, type Role } from './role'
import { ReturnedList } from './ReturnedList'
import { ScheduledFailures } from './ScheduledFailures'
import { NightBlock, ParkedBlock, QueueBlock, RunningBlock } from './RunBlocks'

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

function stubFetch(make: () => Response) {
  vi.stubGlobal('fetch', vi.fn().mockImplementation(() => Promise.resolve(make())))
}

function renderWithClient(ui: React.ReactElement) {
  client = newQueryClient()
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
}

const questions = [
  { repo: 'o/a', number: 7, title: 'First', url: 'https://x/7', question: 'why?', answer_url: 'https://x/7#a', need: 'do' },
  { repo: 'o/b', number: 9, title: 'Second', url: 'https://x/9', question: 'how?', answer_url: 'https://x/9#a', need: 'decide' },
]

describe('QuestionList', () => {
  it('shows repo and number, title link, question text and answer link per item', async () => {
    stubFetch(() => json({ questions }))
    renderWithClient(<QuestionList />)

    expect(await screen.findByText('o/a#7')).toBeTruthy()
    const region = screen.getByRole('region', { name: 'Open questions' })
    expect(region.id).toBe('questions')
    // The pill reads "2 items" to a screen reader, not a bare number.
    expect(within(region).getByText('2').textContent).toBe('2 items')
    // Open questions call for hands: the count and the icon tile take act once there is one.
    expect(within(region).getByText('2').className).toContain(roleClass('act'))
    expect(region.querySelector('[data-role]')?.getAttribute('data-role')).toBe('act')
    expect(screen.getByText('o/b#9')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'First' }).getAttribute('href')).toBe('/api/latest-comment?repo=o%2Fa&issue=7')
    expect(screen.getByRole('link', { name: 'o/a#7' }).getAttribute('href')).toBe('/api/latest-comment?repo=o%2Fa&issue=7')
    expect(screen.getByRole('link', { name: 'Second' }).getAttribute('href')).toBe('/api/latest-comment?repo=o%2Fb&issue=9')
    expect(screen.getByText('why?')).toBeTruthy()
    expect(screen.getByText('how?')).toBeTruthy()
    const answers = screen.getAllByRole('link', { name: 'Answer' })
    expect(answers.map((a) => a.getAttribute('href'))).toEqual(['https://x/7#a', 'https://x/9#a'])
    for (const a of answers) {
      expect(a.getAttribute('target')).toBe('_blank')
      expect(a.getAttribute('rel')).toBe('noopener noreferrer')
    }
    expect(screen.getByRole('link', { name: 'First' }).getAttribute('target')).toBe('_blank')
    expect(screen.getByRole('link', { name: 'First' }).className).toContain(LINK_CLASS)
  })

  it('shows the kind of each question, decide or do', async () => {
    stubFetch(() => json({ questions }))
    renderWithClient(<QuestionList />)

    const first = (await screen.findByText('why?')).closest('li') as HTMLElement
    const second = screen.getByText('how?').closest('li') as HTMLElement
    expect(within(first).getByText('do')).toBeTruthy()
    expect(within(second).getByText('decide')).toBeTruthy()
    for (const label of [within(first).getByText('do'), within(second).getByText('decide')]) {
      expect(label.className).toContain('bg-act-container')
      expect(label.className).toContain('text-on-act-container')
    }
  })

  it('renders question text as text, never as markup', async () => {
    const text = 'regel 1\nregel 2 <script>x</script>'
    stubFetch(() => json({ questions: [{ ...questions[0], question: text }] }))
    const { container } = renderWithClient(<QuestionList />)

    const el = await screen.findByText((_, node) => node?.textContent === text && node.children.length === 0)
    expect(el.className).toContain('whitespace-pre-wrap')
    expect(container.querySelector('script')).toBeNull()
  })

  it('shows the count pill 1 for a single question', async () => {
    stubFetch(() => json({ questions: [questions[0]] }))
    renderWithClient(<QuestionList />)
    const region = screen.getByRole('region', { name: 'Open questions' })
    await within(region).findByText('o/a#7')
    expect(within(region).getByText('1')).toBeTruthy()
  })

  it('shows the empty text', async () => {
    stubFetch(() => json({ questions: [] }))
    renderWithClient(<QuestionList />)
    expect(await screen.findByText('No open questions')).toBeTruthy()
  })

  it('shows the not-configured alert on 503', async () => {
    stubFetch(() => json({ detail: 'forge not configured' }, 503))
    renderWithClient(<QuestionList />)
    expect((await screen.findByRole('alert')).textContent).toBe(
      'Forge not configured — set GH_TOKEN, and --repo or [dispatch] repos in host.toml',
    )
    expect(screen.queryByText('No open questions')).toBeNull()
  })

  it('keeps old items and shows an alert when a refetch fails with 502', async () => {
    let res = () => json({ questions })
    stubFetch(() => res())
    renderWithClient(<QuestionList />)
    expect(await screen.findByText('o/a#7')).toBeTruthy()

    res = () => json({ detail: 'bad gateway' }, 502)
    await act(async () => {
      await client?.refetchQueries()
    })

    expect(screen.getByText('o/a#7')).toBeTruthy()
    expect((await screen.findByRole('alert')).textContent).toMatch(/^Forge unreachable: /)
  })
})

describe('ReturnedList', () => {
  it('shows repo and number, title link and reason', async () => {
    stubFetch(() =>
      json({ returned: [{ repo: 'o/a', number: 3, title: 'Back', url: 'https://x/3', reason: 'unclear AC' }] }),
    )
    renderWithClient(<ReturnedList />)

    expect(await screen.findByText('o/a#3')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Back' }).getAttribute('href')).toBe('/api/latest-comment?repo=o%2Fa&issue=3')
    expect(screen.getByRole('link', { name: 'o/a#3' }).getAttribute('href')).toBe('/api/latest-comment?repo=o%2Fa&issue=3')
    expect(screen.getByText('unclear AC')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Back' }).getAttribute('target')).toBe('_blank')
    const pill = within(screen.getByRole('region', { name: 'Returned' })).getByText('1')
    expect(pill.textContent).toBe('1 item')
    expect(pill.getAttribute('title')).toBe('1 item')
  })

  it('shows the empty text', async () => {
    stubFetch(() => json({ returned: [] }))
    renderWithClient(<ReturnedList />)
    expect(await screen.findByText('No returned issues')).toBeTruthy()
  })

  it('shows the not-configured alert on 503', async () => {
    stubFetch(() => json({ detail: 'x' }, 503))
    renderWithClient(<ReturnedList />)
    expect((await screen.findByRole('alert')).textContent).toBe(
      'Forge not configured — set GH_TOKEN, and --repo or [dispatch] repos in host.toml',
    )
  })
})

describe('CleanupList', () => {
  it('shows repo, issue, workspace id, path and reason', async () => {
    stubFetch(() =>
      json({
        cleanup: [
          { repo: 'o/r', issue: 7, workspace_id: 'ws-1', path: '/w/ws-1', reason: 'dirty worktree' },
        ],
      }),
    )
    renderWithClient(<CleanupList />)

    expect(await screen.findByText('o/r#7')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'o/r#7' }).getAttribute('href')).toBe('/api/latest-comment?repo=o%2Fr&issue=7')
    expect(screen.getByRole('link', { name: 'o/r#7' }).getAttribute('target')).toBe('_blank')
    expect(screen.getByText('ws-1')).toBeTruthy()
    const path = screen.getByText('/w/ws-1')
    expect(path.tagName).toBe('CODE')
    expect(screen.getByText('dirty worktree')).toBeTruthy()
    expect(screen.getByRole('region', { name: 'Workspaces to clean up' })).toBeTruthy()
  })

  it('shows the recovery recipe only when the leftover has one', async () => {
    stubFetch(() =>
      json({
        cleanup: [
          { repo: 'o/r', issue: 7, workspace_id: 'ws-1', path: '/w/ws-1', reason: 'unfinished merge', recovery: 'git -C /w/ws-1 merge --abort' },
          { repo: 'o/r', issue: 8, workspace_id: 'ws-2', path: '/w/ws-2', reason: 'dirty worktree' },
        ],
      }),
    )
    renderWithClient(<CleanupList />)

    const recipe = await screen.findByText('git -C /w/ws-1 merge --abort')
    expect(recipe.tagName).toBe('CODE')
    expect(screen.getAllByText(/Recover:/)).toHaveLength(1)
  })

  function stubCleanup(workspaceUrl: string, workspaceId: string) {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) =>
        Promise.resolve(
          url === '/api/runs'
            ? json({ runs: [], deferred: [], workspace_url: workspaceUrl, night: '' })
            : json({ cleanup: [{ repo: 'o/r', issue: 7, workspace_id: workspaceId, path: '/w/x', reason: 'merged' }] }),
        ),
      ),
    )
  }

  it('links the workspace id to kenn-forge in a new tab', async () => {
    stubCleanup('http://127.0.0.1:8091', 'ws 1')
    renderWithClient(<CleanupList />)

    const link = await screen.findByRole('link', { name: 'ws 1, opens kenn-forge in a new tab' })
    expect(link.getAttribute('href')).toBe('http://127.0.0.1:8091/terminal/ws%201')
    expect(link.getAttribute('target')).toBe('_blank')
    expect(link.getAttribute('rel')).toBe('noopener noreferrer')
  })

  it('shows the workspace id without a link when there is no forge url', async () => {
    stubCleanup('', 'ws-1')
    renderWithClient(<CleanupList />)

    expect(await screen.findByText('o/r#7')).toBeTruthy()
    await waitFor(() => expect(client?.getQueryState(queryKeys.runs)?.status).toBe('success'))
    expect(screen.getByText('ws-1').tagName).toBe('CODE')
    expect(screen.queryByRole('link', { name: /ws-1/ })).toBeNull()
  })

  it('shows no workspace link without a workspace id', async () => {
    stubCleanup('http://127.0.0.1:8091', '')
    renderWithClient(<CleanupList />)

    expect(await screen.findByText('o/r#7')).toBeTruthy()
    await waitFor(() => expect(client?.getQueryState(queryKeys.runs)?.status).toBe('success'))
    expect(screen.getAllByRole('link').map((a) => a.getAttribute('href'))).toEqual(['/api/latest-comment?repo=o%2Fr&issue=7'])
  })

  it('shows the empty text', async () => {
    stubFetch(() => json({ cleanup: [] }))
    renderWithClient(<CleanupList />)
    expect(await screen.findByText('No workspaces to clean up')).toBeTruthy()
  })

  it('shows a neutral alert on a 500, not the forge text', async () => {
    stubFetch(() => json({ detail: 'db closed' }, 500))
    renderWithClient(<CleanupList />)
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toBe('Cleanup list unavailable: db closed — reload the page to retry')
    expect(alert.textContent).not.toContain('Forge unreachable')
  })
})

const run = {
  repo: 'o/a',
  issue: 3,
  title: 'Add the runs card',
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

function body(over: Record<string, unknown> = {}) {
  return { runs: [run], deferred: [], workspace_url: 'http://127.0.0.1:8091', night: '21:00-08:00', ...over }
}

function deferred(issue: number, reason: string) {
  return { repo: 'o/a', issue, title: `Deferred ${issue}`, reason, at: '2026-11-01T09:05:00Z' }
}

async function renderRunning(b: unknown = body()) {
  stubFetch(() => json(b))
  renderWithClient(<RunningBlock />)
  const region = screen.getByRole('region', { name: 'Running runs' })
  await waitFor(() => expect(within(region).queryByText('Loading…')).toBeNull())
  return region
}

function segmentKinds(el: HTMLElement): Array<string | null> {
  return Array.from(el.querySelectorAll('[data-segment]')).map((n) => n.getAttribute('data-segment'))
}

describe('RunningBlock', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-11-01T11:05:00Z'))
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('shows progress, stand badge and duration of an SDD run', async () => {
    const region = await renderRunning()
    expect(within(region).getByText('3/7')).toBeTruthy()
    expect(segmentKinds(within(region).getByLabelText('task 3 of 7 · build'))).toEqual([
      'done', 'done', 'build', 'pending', 'pending', 'pending', 'pending',
    ])
    expect(within(region).getByText('working').className).toContain(roleClass('think'))
    expect(within(region).getByText('2 h 5 min')).toBeTruthy()
    expect(within(region).getByText('2 h 5 min').closest('[title]')?.getAttribute('title')).toMatch(/^running since \d\d:\d\d$/)
  })

  it('shows review and final review progress', async () => {
    const region = await renderRunning(
      body({ runs: [{ ...run, step: 'final-review', task: 5, tasks: 5 }] }),
    )
    expect(within(region).getByText('5/5')).toBeTruthy()
    expect(segmentKinds(within(region).getByLabelText('final review'))).toEqual(Array(5).fill('final'))
  })

  it('labels a review step', async () => {
    const region = await renderRunning(body({ runs: [{ ...run, step: 'review', task: 5, tasks: 6 }] }))
    expect(segmentKinds(within(region).getByLabelText('task 5 of 6 · review'))).toEqual([
      'done', 'done', 'done', 'done', 'review', 'pending',
    ])
  })

  it('shows only the phase when there are no tasks', async () => {
    const region = await renderRunning(body({ runs: [{ ...run, tasks: 0, task: 0, step: '', phase: 'plan-review' }] }))
    expect(within(region).getByText('plan-review')).toBeTruthy()
    expect(within(region).queryByText(/^\d+\/\d+$/)).toBeNull()
  })

  it('shows the done and not-measured stands', async () => {
    const region = await renderRunning(
      body({ runs: [{ ...run, stand: 'done' }, { ...run, issue: 4, stand: '' }] }),
    )
    const done = within(region).getByText('done · next tick decides')
    expect(done.closest('[title]')?.getAttribute('title')).toBe(
      'Claude finished its turn; the next tick decides: handoff, done, question or returned',
    )
    expect(done.className).toContain(roleClass('done'))
    expect(within(region).getByText('not measured').className).toContain(roleClass('neutral'))
  })

  it('draws progress as one meter: done-mark, on-surface-variant, track', async () => {
    const region = await renderRunning()
    const meter = within(region).getByLabelText('task 3 of 7 · build')
    const cls = (s: string) => meter.querySelector(`[data-segment="${s}"]`)?.className ?? ''
    expect(cls('done')).toContain('bg-done-mark')
    expect(cls('build')).toContain('bg-on-surface-variant')
    expect(cls('pending')).toContain('bg-surface-container-high')
    expect(meter.getAttribute('title')).toBe('task 3 of 7 · build')
    expect(meter.innerHTML).not.toMatch(/lh-|#[0-9a-f]{3,6}/i)
  })

  it('shows the waiting stand', async () => {
    const region = await renderRunning(body({ runs: [{ ...run, stand: 'waiting' }] }))
    expect(within(region).getByText('waiting').className).toContain(roleClass('wait'))
    expect(within(region).queryByText('working')).toBeNull()
  })

  it('links the workspace in a new tab', async () => {
    const region = await renderRunning()
    const link = within(region).getByRole('link', { name: 'ws-3, opens kenn-forge in a new tab' })
    expect(link.getAttribute('href')).toBe('http://127.0.0.1:8091/terminal/ws-3')
    expect(link.getAttribute('target')).toBe('_blank')
  })

  it('shows the workspace without a link when there is no url', async () => {
    const region = await renderRunning(body({ workspace_url: '' }))
    const code = within(region).getByText('ws-3')
    expect(code.tagName).toBe('CODE')
    expect(within(region).queryByRole('link', { name: /ws-3/ })).toBeNull()
  })

  it('keeps the command in the tooltip, not in the visible row', async () => {
    const region = await renderRunning()
    const tip = within(region).getByRole('tooltip')
    expect(within(tip).getByText('/lighthouse-start-issue')).toBeTruthy()
    expect(tip.textContent).toContain('board')
    expect(tip.textContent).toContain('software')
    expect(tip.textContent).toMatch(/started \d\d:\d\d/)
    expect(within(region).getByRole('button', { name: 'Run details' }).getAttribute('aria-describedby')).toBe(tip.id)
    const row = within(region).getByRole('listitem')
    const clone = row.cloneNode(true) as HTMLElement
    clone.querySelector('[role="tooltip"]')?.remove()
    expect(clone.textContent).not.toContain('/lighthouse-start-issue')
  })

  it('shows no open or parked chip', async () => {
    const region = await renderRunning()
    const row = within(region).getByRole('listitem')
    expect(within(row).queryByText('open')).toBeNull()
    expect(within(row).queryByText('parked')).toBeNull()
  })

  it('keeps a parked run out of Running and in Parked', async () => {
    stubFetch(() => json(body({ runs: [{ ...run, state: 'parked' }] })))
    renderWithClient(
      <>
        <RunningBlock />
        <ParkedBlock />
      </>,
    )
    const parked = screen.getByRole('region', { name: 'Parked runs' })
    expect(await within(parked).findByText('o/a#3')).toBeTruthy()
    const running = screen.getByRole('region', { name: 'Running runs' })
    expect(within(running).queryByText('o/a#3')).toBeNull()
    expect(within(running).getByText('No running runs')).toBeTruthy()
    expect(within(parked).getByText(/Stopped mid-run by the usage brake/)).toBeTruthy()
  })

  it('shows the empty texts', async () => {
    stubFetch(() => json(body({ runs: [] })))
    renderWithClient(
      <>
        <RunningBlock />
        <ParkedBlock />
        <QueueBlock />
        <NightBlock />
      </>,
    )
    expect(await screen.findByText('No running runs')).toBeTruthy()
    expect(screen.getByText('No parked runs')).toBeTruthy()
    expect(screen.getByText('Nothing in the queue')).toBeTruthy()
    expect(screen.getByText('Nothing waiting for the night')).toBeTruthy()
  })

  it('shows the runs error in Running and a short text elsewhere', async () => {
    stubFetch(() => json({ detail: 'db closed' }, 500))
    renderWithClient(
      <>
        <RunningBlock />
        <QueueBlock />
      </>,
    )
    expect(await within(screen.getByRole('region', { name: 'Running runs' })).findByRole('alert')).toBeTruthy()
    expect(screen.getAllByRole('alert').map((a) => a.textContent)).toEqual([
      'Runs unavailable: db closed — reload the page to retry',
      'Runs unavailable — reload the page to retry',
    ])
  })
})

describe('Queue and Night', () => {
  const list = [deferred(4, 'night'), deferred(5, 'night window'), deferred(6, 'slots: 4 of 4 in use')]

  it('splits deferred on the exact reason night', () => {
    const { queue, night } = splitDeferred(list)
    expect(night.map((d) => d.issue)).toEqual([4])
    expect(queue.map((d) => d.issue)).toEqual([5, 6])
  })

  it('shows queue rows with the reason badge and night rows apart', async () => {
    stubFetch(() => json(body({ deferred: list })))
    renderWithClient(
      <>
        <QueueBlock />
        <NightBlock />
      </>,
    )
    const queue = screen.getByRole('region', { name: 'Queue' })
    const night = screen.getByRole('region', { name: 'Night' })
    expect(await within(queue).findAllByRole('listitem')).toHaveLength(2)
    expect(within(night).getAllByRole('listitem')).toHaveLength(1)
    expect(within(queue).getByText('slots: 4 of 4 in use')).toBeTruthy()
    expect(within(queue).getByText('night window').className).toContain(roleClass('wait'))
    expect(within(queue).getByText('Ready to start, held by a brake. The next tick with room starts it.')).toBeTruthy()
    expect(within(night).getByText('Deferred 4')).toBeTruthy()
    expect(within(night).getByText('Handed off for the night window. Starts from 21:00.')).toBeTruthy()
  })

  it('omits the start time when night is empty', async () => {
    stubFetch(() => json(body({ deferred: list, night: '' })))
    renderWithClient(<NightBlock />)
    expect(await screen.findByText('Handed off for the night window.')).toBeTruthy()
  })
})

describe('Summary', () => {
  function stubRoutes(cleanup: () => Response) {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: RequestInfo | URL) => {
        const url = String(input)
        if (url.includes('/api/questions')) return Promise.resolve(json({ questions: [questions[0]] }))
        if (url.includes('/api/returned')) return Promise.resolve(json({ returned: [] }))
        if (url.includes('/api/cleanup')) return Promise.resolve(cleanup())
        return Promise.resolve(
          json(
            body({
              runs: [run, { ...run, issue: 4 }, { ...run, issue: 5, state: 'parked' }],
              deferred: [deferred(6, 'slots: 4 of 4 in use'), deferred(7, 'night')],
            }),
          ),
        )
      }),
    )
  }

  it('shows a summary tile per block', async () => {
    stubRoutes(() => json({ cleanup: [] }))
    renderWithClient(<Summary />)
    const nav = screen.getByRole('navigation', { name: 'Summary' })
    // A tile with something in it takes the meaning of its panel; an empty tile and Night stay neutral.
    const expected: Array<[string, string, string, Role]> = [
      ['Questions', '1', '#questions', 'act'],
      ['Returned', '0', '#returned', 'neutral'],
      ['Running', '2', '#running', 'think'],
      ['Parked', '1', '#parked', 'wait'],
      ['Queue', '1', '#queue', 'wait'],
      ['Night', '1', '#night', 'neutral'],
      ['To clean up', '0', '#cleanup', 'neutral'],
    ]
    const links = within(nav).getAllByRole('link')
    expect(links.map((l) => l.getAttribute('href'))).toEqual(expected.map((e) => e[2]))
    for (const [label, count, href, role] of expected) {
      const link = await within(nav).findByRole('link', { name: new RegExp(`^${count} ?${label}$`) })
      expect(link.getAttribute('href')).toBe(href)
      expect(link.getAttribute('target')).toBeNull()
      expect(link.className).not.toContain('decoration-1')
      await waitFor(() => expect(link.textContent).toBe(`${count}${label}`))
      expect(link.querySelector('span')?.className).toContain(roleClass(role))
      // The name is the visible text, so it contains it (WCAG 2.5.3, axe label-content-name-mismatch).
      expect(link.getAttribute('aria-label')).toBeNull()
    }
  })

  it('draws a tile without a border', async () => {
    stubRoutes(() => json({ cleanup: [] }))
    renderWithClient(<Summary />)
    const nav = screen.getByRole('navigation', { name: 'Summary' })
    const links = within(nav).getAllByRole('link')
    expect(links.length).toBeGreaterThan(0)
    for (const link of links) expect(link.className).not.toMatch(/\bborder\b/)
  })

  it('shows a dash instead of the number when a query fails', async () => {
    stubRoutes(() => json({ detail: 'db closed' }, 500))
    renderWithClient(<Summary />)
    const nav = screen.getByRole('navigation', { name: 'Summary' })
    const clean = within(nav).getByRole('link', { name: /To clean up$/ })
    await waitFor(() => expect(within(nav).getByRole('link', { name: /^1 ?Questions$/ }).textContent).toBe('1Questions'))
    await waitFor(() => expect(clean.querySelector('[aria-hidden=true]')?.textContent).toBe('–'))
    expect(within(nav).getByRole('link', { name: /^unavailable ?To clean up$/ })).toBe(clean)
  })
})

describe('scheduled runs', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-11-01T11:05:00Z'))
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  const scheduled = (schedule: string, over: Record<string, unknown> = {}) => ({
    ...run,
    issue: 0,
    title: '',
    schedule,
    trigger: 'scheduled',
    command: '',
    phase: '',
    task: 0,
    tasks: 0,
    step: '',
    workspace_id: `ws-${schedule}`,
    ...over,
  })

  it('shows two open scheduled runs by schedule name and no issue number', async () => {
    const region = await renderRunning(
      body({ runs: [scheduled('codebase-map', { pr_at: '2026-11-01T10:40:00Z' }), scheduled('reflect'), run] }),
    )
    expect(within(region).getAllByRole('listitem')).toHaveLength(3)
    expect(within(region).getByText('o/a · scheduled codebase-map')).toBeTruthy()
    expect(within(region).getByText('o/a · scheduled reflect')).toBeTruthy()
    expect(within(region).queryByText(/#0/)).toBeNull()
    const links = within(region).getAllByRole('link').map((a) => a.getAttribute('href'))
    expect(links.filter((h) => h?.includes('issue=0'))).toEqual([])
    expect(within(region).getByRole('link', { name: 'o/a#3' })).toBeTruthy()
    expect(within(region).getByText(/^PR open since \d\d:\d\d$/)).toBeTruthy()
    expect(within(region).getAllByText(/^PR open since/)).toHaveLength(1)
  })

  it('shows a deferred scheduled run in the queue by schedule name', async () => {
    stubFetch(() =>
      json(body({ deferred: [{ repo: 'o/a', issue: 0, schedule: 'nightly', title: '', reason: 'usage: 95%', at: '2026-11-01T09:05:00Z' }] })),
    )
    renderWithClient(<QueueBlock />)
    const queue = screen.getByRole('region', { name: 'Queue' })
    expect(await within(queue).findByText('o/a · scheduled nightly')).toBeTruthy()
    expect(within(queue).queryByRole('link')).toBeNull()
    expect(within(queue).getByText('usage: 95%')).toBeTruthy()
  })

  it('shows a scheduled leftover by schedule name', async () => {
    stubFetch(() =>
      json({ cleanup: [{ repo: 'o/r', issue: 0, schedule: 'nightly', workspace_id: 'ws-n', path: '/w/ws-n', reason: 'forced remove refused' }] }),
    )
    renderWithClient(<CleanupList />)
    expect(await screen.findByText('o/r · scheduled nightly')).toBeTruthy()
    expect(screen.queryByText(/#0/)).toBeNull()
  })
})

describe('ScheduledFailures', () => {
  const nightly = {
    repo: 'o/r',
    schedule: 'nightly',
    slot: '2026-11-18T03:00:00Z',
    reason: 'exit 1',
    ended_at: '2026-11-18T03:10:00Z',
    run_id: 42,
    count: 3,
    seen_at: '2026-11-16T03:10:00Z',
  }
  const reflect = {
    repo: 'o/s',
    schedule: 'reflect',
    slot: '2026-11-17T22:00:00Z',
    reason: 'timeout',
    ended_at: '2026-11-17T23:00:00Z',
    run_id: 43,
    count: 1,
    seen_at: '',
  }

  it('shows repo, job, slot, reason, count since and a Mark seen button per job', async () => {
    stubFetch(() => json({ failures: [nightly, reflect] }))
    renderWithClient(<ScheduledFailures />)

    const region = await screen.findByRole('region', { name: 'Failed scheduled runs' })
    const rows = within(region).getAllByRole('listitem')
    expect(rows).toHaveLength(2)
    const [first, second] = rows as [HTMLElement, HTMLElement]
    expect(within(first).getByText('o/r · scheduled nightly')).toBeTruthy()
    expect(within(first).getByText('slot 2026-11-18T03:00:00Z')).toBeTruthy()
    expect(within(first).getByText('exit 1')).toBeTruthy()
    expect(within(first).getByText('3× since 2026-11-16T03:10:00Z')).toBeTruthy()
    expect(within(first).getByRole('button', { name: 'Mark seen' })).toBeTruthy()
    // A failed run carries an error label with words, and the panel takes error.
    expect(within(first).getByText('Failed').className).toContain(roleClass('error'))
    expect(region.querySelector('[data-role]')?.getAttribute('data-role')).toBe('error')
    expect(within(second).getByText('o/s · scheduled reflect')).toBeTruthy()
    expect(within(second).getByText('slot 2026-11-17T22:00:00Z')).toBeTruthy()
    expect(within(second).getByText('timeout')).toBeTruthy()
    expect(within(second).getByText('1× since start')).toBeTruthy()
  })

  it('renders nothing while pending', () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise<Response>(() => {})))
    const { container } = renderWithClient(<ScheduledFailures />)
    expect(container.innerHTML).toBe('')
  })

  it('renders nothing on an empty list', async () => {
    stubFetch(() => json({ failures: [] }))
    const { container } = renderWithClient(<ScheduledFailures />)
    await waitFor(() => expect(client?.getQueryState(queryKeys.scheduledFailures)?.status).toBe('success'))
    expect(container.innerHTML).toBe('')
  })

  it('posts the job and its ended_at on Mark seen and drops the row from the answer', async () => {
    const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) =>
      Promise.resolve(
        url === '/api/scheduled/seen' && init?.method === 'POST'
          ? json({ failures: [reflect] })
          : json({ failures: [nightly, reflect] }),
      ),
    )
    vi.stubGlobal('fetch', fetchMock)
    renderWithClient(<ScheduledFailures />)

    const row = (await screen.findByText('o/r · scheduled nightly')).closest('li') as HTMLElement
    fireEvent.click(within(row).getByRole('button', { name: 'Mark seen' }))

    await waitFor(() => expect(screen.queryByText('o/r · scheduled nightly')).toBeNull())
    expect(screen.getByText('o/s · scheduled reflect')).toBeTruthy()
    const posts = fetchMock.mock.calls.filter(([url]) => url === '/api/scheduled/seen')
    expect(posts).toHaveLength(1)
    const [, init] = posts[0] as [string, RequestInit]
    expect(init.method).toBe('POST')
    expect(JSON.parse(init.body as string)).toEqual({ repo: 'o/r', schedule: 'nightly', through: '2026-11-18T03:10:00Z' })
  })

  it('keeps the row and shows the error when Mark seen fails', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) =>
        Promise.resolve(url === '/api/scheduled/seen' ? json({ detail: 'origin mismatch' }, 403) : json({ failures: [nightly] })),
      ),
    )
    renderWithClient(<ScheduledFailures />)

    fireEvent.click(await screen.findByRole('button', { name: 'Mark seen' }))
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toBe('Mark seen failed: origin mismatch — try again')
    expect(screen.getByText('o/r · scheduled nightly')).toBeTruthy()
  })

  it('shows an alert when the list is unavailable', async () => {
    stubFetch(() => json({ detail: 'db closed' }, 500))
    renderWithClient(<ScheduledFailures />)
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toBe('Failed scheduled runs unavailable: db closed — reload the page to retry')
  })
})
