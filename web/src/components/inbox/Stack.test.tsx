import { QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { newQueryClient, queryKeys } from '@/lib/queries'
import { expectEmptyState, expectErrorState } from '@/test/emptyError'
import { roleClass } from '../role'
import { InboxTab } from './InboxTab'
import { Stacks } from './Stacks'

const clients: ReturnType<typeof newQueryClient>[] = []

afterEach(() => {
  cleanup()
  clients.splice(0).forEach((c) => c.clear())
  vi.unstubAllGlobals()
  localStorage.clear()
})

function renderStacks() {
  const client = newQueryClient()
  clients.push(client)
  render(
    <QueryClientProvider client={client}>
      <Stacks />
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

type Source = { slug: string; state: 'off' | 'failed' | 'loading' | 'ready'; refreshing: boolean; built_at?: string; error?: string }
type Role = { ok: boolean; login: string; reason: string }
type Finding = { rule: string; issue: number; repo: string; reason: string; fix: string }
type Body = {
  answer_role?: Role
  contradictions?: Finding[] | null
  contradictions_unchecked?: Array<{ repo: string; rule: string; reason: string }> | null
  needs_action: Array<{ repo: string }>
  needs_session: Array<{ repo: string }>
  needs_action_blocked?: number
  needs_session_blocked?: number
  sources?: Source[]
}

// Answers as the server does: `sources` names every repo (by default every repo of the items,
// ready), and a repo in ?hidden= is `off` and left out of the items.
function answer(body: Body, url: string): Body {
  const hidden = new Set(new URL(url, 'http://x').searchParams.get('hidden')?.split(',') ?? [])
  const repos = [...body.needs_action, ...body.needs_session].map((i) => i.repo)
  const sources = body.sources ?? [...new Set(repos)].sort().map((slug): Source => ({ slug, state: 'ready', refreshing: false }))
  const keep = <T extends { repo: string }>(items: T[] | undefined) => items?.filter((i) => !hidden.has(i.repo))
  return {
    contradictions: body.contradictions,
    contradictions_unchecked: body.contradictions_unchecked,
    needs_action: keep(body.needs_action) ?? [],
    needs_session: keep(body.needs_session) ?? [],
    needs_action_blocked: body.needs_action_blocked,
    needs_session_blocked: body.needs_session_blocked,
    sources: sources.map((s) => (hidden.has(s.slug) ? { slug: s.slug, state: 'off', refreshing: false } : s)),
    answer_role: body.answer_role,
  }
}

function stubInbox(body: unknown, status = 200) {
  const fetch = vi
    .fn()
    .mockImplementation((url: string) =>
      url.startsWith('/api/inbox') ? reply(status === 200 ? answer(body as Body, url) : body, status) : new Promise<Response>(() => {}),
    )
  vi.stubGlobal('fetch', fetch)
  return fetch
}

const base = {
  repo: 'o/r',
  number: 1,
  title: 't',
  url: 'https://github.com/o/r/issues/1',
  question: '',
  need: '',
  answer_url: '',
  returned: '',
  blocked: false,
  has_milestone: false,
  blocked_by: [],
  prio_weight: 0,
}

const region = (name: RegExp) => screen.getByRole('region', { name })
const ACTION = /^Needs action now$/
const SESSION = /^Needs session now$/

async function loaded() {
  await waitFor(() => expect(screen.queryAllByText('Loading…')).toHaveLength(0))
}

describe('Stacks', () => {
  it('a question row shows its need tag, the question text and an answer link to answer_url', async () => {
    stubInbox({
      needs_action: [
        { ...base, number: 7, title: 'Pick a name', need: 'decide', question: 'A or B?\nSay which.', answer_url: 'https://github.com/o/r/issues/7#reply' },
      ],
      needs_session: [],
    })
    renderStacks()
    await loaded()
    const stack = region(ACTION)
    expect(within(stack).getByText('decide')).toBeTruthy()
    expect(within(stack).getByText(/A or B\?/).textContent).toBe('A or B?\nSay which.')
    expect(within(stack).getByRole('link', { name: 'answer' }).getAttribute('href')).toBe('https://github.com/o/r/issues/7#reply')
    expect(within(stack).getByRole('link', { name: 'o/r#7' })).toBeTruthy()
    expect(within(stack).getByRole('link', { name: 'Pick a name' })).toBeTruthy()
  })

  it('a row links its number and title to the latest comment and the answer link opens safely in a new tab', async () => {
    stubInbox({ needs_action: [{ ...base, number: 7, title: 'Pick', question: 'why?', answer_url: 'https://x/7#a' }], needs_session: [] })
    renderStacks()
    await loaded()
    const stack = region(ACTION)
    for (const name of ['o/r#7', 'Pick']) {
      const link = within(stack).getByRole('link', { name })
      expect(link.getAttribute('href')).toBe('/api/latest-comment?repo=o%2Fr&issue=7')
      expect(link.getAttribute('target')).toBe('_blank')
    }
    const answer = within(stack).getByRole('link', { name: 'answer' })
    expect(answer.getAttribute('target')).toBe('_blank')
    expect(answer.getAttribute('rel')).toBe('noopener noreferrer')
  })

  it('renders question text as text, never as markup, and the need tag takes the act role', async () => {
    const text = 'regel 1\nregel 2 <script>x</script>'
    stubInbox({ needs_action: [{ ...base, need: 'do', question: text }], needs_session: [] })
    renderStacks()
    await loaded()
    const stack = region(ACTION)
    const el = within(stack).getByText((_, node) => node?.textContent === text && node.children.length === 0)
    expect(el.className).toContain('whitespace-pre-wrap')
    expect(stack.querySelector('script')).toBeNull()
    expect(within(stack).getByText('do').className).toContain(roleClass('act'))
  })

  it('a row without a question shows no need tag and no answer link', async () => {
    stubInbox({ needs_action: [], needs_session: [{ ...base, title: 'Plain' }] })
    renderStacks()
    await loaded()
    const stack = region(SESSION)
    expect(within(stack).getByRole('link', { name: 'Plain' })).toBeTruthy()
    expect(within(stack).queryByRole('link', { name: 'answer' })).toBeNull()
    expect(within(stack).queryByText('decide')).toBeNull()
  })

  it('a returned row shows the reason as returned: <reason>', async () => {
    stubInbox({ needs_action: [], needs_session: [{ ...base, returned: 'spec unclear' }] })
    renderStacks()
    await loaded()
    expect(within(region(SESSION)).getByText('returned: spec unclear')).toBeTruthy()
  })

  it.each([
    ['a blocker in the same repo', true, [{ repo: 'o/r', issue: 5 }], ['blocked by #5']],
    ['a blocker in another repo', true, [{ repo: 'x/y', issue: 5 }], ['blocked by x/y#5']],
    ['two blockers', true, [{ repo: 'o/r', issue: 5 }, { repo: 'x/y', issue: 9 }], ['blocked by #5', 'blocked by x/y#9']],
    ['a label-only block', true, [], ['blocked']],
    ['no block', false, [], []],
  ])('%s gives the blocked tags %j', async (_n, blocked, blocked_by, tags) => {
    // Only a needs_session item can still be blocked: needs_action and a block exclude each other.
    stubInbox({ needs_action: [], needs_session: [{ ...base, blocked, blocked_by }] })
    renderStacks()
    await loaded()
    const stack = region(SESSION)
    const found = within(stack)
      .queryAllByText(/^blocked/)
      .map((e) => e.textContent)
    expect(found).toEqual(tags)
    expect(stack.textContent).not.toMatch(/#0/)
  })

  it('counts the items of each stack in its title', async () => {
    stubInbox({
      needs_action: [{ ...base, number: 1 }, { ...base, number: 2 }],
      needs_session: [{ ...base, number: 3 }],
    })
    renderStacks()
    await loaded()
    expect(within(region(ACTION)).getByTitle('2 items')).toBeTruthy()
    expect(within(region(SESSION)).getByTitle('1 item')).toBeTruthy()
  })

  it('[UI-16] an empty stack says what belongs there and the next step', async () => {
    stubInbox({ needs_action: [], needs_session: [], sources: [{ slug: 'o/r', state: 'ready', refreshing: false }] })
    renderStacks()
    await loaded()
    expectEmptyState(region(ACTION), { what: /Nothing needs your action/, next: /open question/ })
    expectEmptyState(region(SESSION), { what: /Nothing needs a session/, next: /session with you appears here/ })
    expect(within(region(ACTION)).getByTitle('0 items')).toBeTruthy()
  })

  it('[UI-16] a failed read shows the error in both stacks, never an empty stack', async () => {
    stubInbox({ detail: 'inbox: planning: boom' }, 502)
    renderStacks()
    await waitFor(() => expect(screen.getAllByRole('alert')).toHaveLength(2))
    for (const name of [ACTION, SESSION]) {
      expectErrorState(region(name), { what: /Forge unreachable: inbox: planning: boom/, next: /reload/i })
      expect(region(name).textContent).not.toMatch(/Nothing needs/)
      expect(within(region(name)).queryByTitle(/items?$/)).toBeNull()
    }
  })

  it('[UI-16] a failed refetch hides the earlier list and its count behind the error', async () => {
    stubInbox({ needs_action: [{ ...base, title: 'Old row' }], needs_session: [] })
    const client = renderStacks()
    await screen.findByRole('link', { name: 'Old row' })
    stubInbox({ detail: 'boom' }, 502)
    await act(() => client.refetchQueries({ queryKey: queryKeys.inbox }))
    await waitFor(() => expect(screen.getAllByRole('alert')).toHaveLength(2))
    expectErrorState(region(ACTION), { what: /Forge unreachable: boom/, next: /reload/i })
    expect(screen.queryByRole('link', { name: 'Old row' })).toBeNull()
    expect(within(region(ACTION)).queryByTitle(/items?$/)).toBeNull()
    expect(region(SESSION).textContent).not.toMatch(/Nothing needs/)
  })

  it('[UI-15] shows the loading state in both stacks while the read is pending', () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise<Response>(() => {})))
    renderStacks()
    for (const name of [ACTION, SESSION]) {
      expect(within(region(name)).getByText('Loading…')).toBeTruthy()
      expect(region(name).textContent).not.toMatch(/Nothing needs/)
    }
  })
})

describe('Stacks blockade note', () => {
  const NOTE = /verborgen door een blokkade/

  it('names the stacks Needs action now and Needs session now', async () => {
    stubInbox({ needs_action: [], needs_session: [] })
    renderStacks()
    await loaded()
    expect(region(ACTION)).toBeTruthy()
    expect(region(SESSION)).toBeTruthy()
  })

  it('shows the note under a stack that has items', async () => {
    stubInbox({ needs_action: [{ ...base, title: 'Shown' }], needs_session: [], needs_action_blocked: 2 })
    renderStacks()
    await loaded()
    expect(within(region(ACTION)).getByRole('link', { name: 'Shown' })).toBeTruthy()
    expect(within(region(ACTION)).getByText('2 verborgen door een blokkade')).toBeTruthy()
    expect(region(SESSION).textContent).not.toMatch(NOTE)
  })

  it('[UI-16] an empty stack with blocked issues shows the note instead of nothing', async () => {
    stubInbox({ needs_action: [], needs_session: [], needs_session_blocked: 3, sources: [{ slug: 'o/r', state: 'ready', refreshing: false }] })
    renderStacks()
    await loaded()
    expectEmptyState(region(SESSION), { what: /3 verborgen door een blokkade/, next: /blockade/ })
    expect(region(SESSION).textContent).not.toMatch(/Nothing needs/)
    expect(within(region(SESSION)).getAllByText(NOTE)).toHaveLength(1)
    expectEmptyState(region(ACTION), { what: /Nothing needs your action/, next: /open question/ })
  })

  it('shows no milestone focus line any more', async () => {
    stubInbox({ needs_action: [], needs_session: [{ ...base }], needs_session_blocked: 1 })
    renderStacks()
    await loaded()
    expect(screen.queryByText(/milestone focus|in focus/)).toBeNull()
  })
})

describe('Stacks milestone and priority filters', () => {
  const segment = (group: string, name: string) => within(screen.getByRole('group', { name: group })).getByRole('button', { name })
  const urls = (fetch: ReturnType<typeof stubInbox>) => fetch.mock.calls.map((c) => c[0] as string)

  it('shows both filters with All on, also with one repo, and asks without filter', async () => {
    const fetch = stubInbox({ needs_action: [], needs_session: [] })
    renderStacks()
    await loaded()
    for (const group of ['Milestone', 'Priority']) {
      expect(segment(group, 'All').getAttribute('aria-pressed')).toBe('true')
      expect(segment(group, 'Yes').getAttribute('aria-pressed')).toBe('false')
      expect(segment(group, 'No').getAttribute('aria-pressed')).toBe('false')
    }
    expect(urls(fetch)).toEqual(['/api/inbox'])
  })

  it('a filter set sends milestone=yes and priority=no and shows the filtered answer', async () => {
    stubInbox({ needs_action: [], needs_session: [{ ...base, title: 'Any' }] })
    renderStacks()
    await screen.findByRole('link', { name: 'Any' })
    const fetch = stubInbox({ needs_action: [], needs_session: [{ ...base, number: 2, title: 'Filtered', has_milestone: true }] })
    fireEvent.click(segment('Milestone', 'Yes'))
    await screen.findByRole('link', { name: 'Filtered' })
    fireEvent.click(segment('Priority', 'No'))
    await waitFor(() => expect(urls(fetch)).toContain('/api/inbox?milestone=yes&priority=no'))
    expect(segment('Milestone', 'Yes').getAttribute('aria-pressed')).toBe('true')
    expect(segment('Priority', 'No').getAttribute('aria-pressed')).toBe('true')
  })

  it('[UI-15] a filter change hides the earlier answer behind the loading state until the filtered one arrives', async () => {
    stubInbox({ needs_action: [], needs_session: [{ ...base, title: 'Unfiltered', has_milestone: false }], needs_session_blocked: 2 })
    renderStacks()
    await screen.findByRole('link', { name: 'Unfiltered' })
    let answer: (r: Response) => void = () => {}
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise<Response>((r) => (answer = r))))
    fireEvent.click(segment('Milestone', 'Yes'))
    await waitFor(() => expect(screen.queryByRole('link', { name: 'Unfiltered' })).toBeNull())
    for (const name of [ACTION, SESSION]) {
      expect(within(region(name)).getByText('Loading…')).toBeTruthy()
      expect(within(region(name)).queryByTitle(/items?$/)).toBeNull()
      expect(region(name).textContent).not.toMatch(/verborgen door een blokkade|Nothing/)
    }
    const body = { needs_action: [], needs_session: [{ ...base, number: 2, title: 'Filtered', has_milestone: true }], sources: [{ slug: 'o/r', state: 'ready', refreshing: false }] }
    answer(new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } }))
    await screen.findByRole('link', { name: 'Filtered' })
    expect(screen.queryAllByText('Loading…')).toHaveLength(0)
  })

  it('the filters stay after a reload', async () => {
    stubInbox({ needs_action: [], needs_session: [] })
    renderStacks()
    await loaded()
    fireEvent.click(segment('Priority', 'Yes'))
    cleanup()
    const fetch = stubInbox({ needs_action: [], needs_session: [] })
    renderStacks()
    await loaded()
    expect(segment('Priority', 'Yes').getAttribute('aria-pressed')).toBe('true')
    expect(urls(fetch)).toEqual(['/api/inbox?priority=yes'])
  })

  it('[UI-16] a stack the filters emptied points at the filters', async () => {
    stubInbox({ needs_action: [], needs_session: [], sources: [{ slug: 'o/r', state: 'ready', refreshing: false }] })
    renderStacks()
    await loaded()
    fireEvent.click(segment('Milestone', 'No'))
    await waitFor(() => expectEmptyState(region(ACTION), { what: /Milestone and Priority filters/, next: /All/ }))
  })
})

describe('Stacks repo filter', () => {
  const two = {
    needs_action: [{ ...base, repo: 'o/a', number: 1, title: 'A action' }],
    needs_session: [
      { ...base, repo: 'o/a', number: 2, title: 'A session' },
      { ...base, repo: 'o/b', number: 3, title: 'B session' },
    ],
  }
  const chip = (name: string) => within(screen.getByRole('group', { name: 'Repos' })).getByRole('button', { name })

  it('shows no filter while every item comes from one repo', async () => {
    stubInbox({ needs_action: [{ ...base }], needs_session: [{ ...base, number: 2 }] })
    renderStacks()
    await loaded()
    expect(screen.queryByRole('group', { name: 'Repos' })).toBeNull()
  })

  it('offers one option per repo of both stacks, all on at first', async () => {
    stubInbox(two)
    renderStacks()
    await loaded()
    expect(chip('o/a').getAttribute('aria-pressed')).toBe('true')
    expect(chip('o/b').getAttribute('aria-pressed')).toBe('true')
  })

  it('a repo switched off leaves both stacks and their counts, and stays off after a reload', async () => {
    stubInbox(two)
    renderStacks()
    await loaded()
    fireEvent.click(chip('o/a'))
    expect(within(region(SESSION)).queryByRole('link', { name: 'A session' })).toBeNull()
    expect(within(region(SESSION)).getByRole('link', { name: 'B session' })).toBeTruthy()
    expect(within(region(SESSION)).getByTitle('1 item')).toBeTruthy()
    cleanup()
    renderStacks()
    await loaded()
    expect(chip('o/a').getAttribute('aria-pressed')).toBe('false')
    expect(within(region(SESSION)).queryByRole('link', { name: 'A session' })).toBeNull()
  })

  it('[UI-16] a stack the filter emptied points at the filter, never says nothing needs you', async () => {
    stubInbox(two)
    renderStacks()
    await loaded()
    fireEvent.click(chip('o/a'))
    expectEmptyState(region(ACTION), { what: /Nothing in the selected repos/, next: /Repos filter/ })
    expect(region(ACTION).textContent).not.toMatch(/Nothing needs/)
  })

  it('the only repo, stored as hidden, keeps its chip so it can be switched back on', async () => {
    localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['o/a'] }))
    stubInbox({ needs_action: [], needs_session: [{ ...base, repo: 'o/a', number: 2, title: 'A session' }], needs_session_blocked: 2 })
    renderStacks()
    await loaded()
    expect(chip('o/a').getAttribute('aria-pressed')).toBe('false')
    fireEvent.click(chip('o/a'))
    // Back on, the one repo needs no filter any more; its issues and its count come back.
    expect(await within(region(SESSION)).findByRole('link', { name: 'A session' })).toBeTruthy()
    expect(await within(region(SESSION)).findByText('2 verborgen door een blokkade')).toBeTruthy()
  })

  it('a repo stored as hidden that has no items any more does not hide a new repo', async () => {
    localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['o/gone'] }))
    stubInbox(two)
    renderStacks()
    await loaded()
    expect(within(region(SESSION)).getByTitle('2 items')).toBeTruthy()
  })
})

describe('Stacks per repo', () => {
  // 08:14 local time, so the expected clock does not depend on the time zone of the test run.
  const AT = new Date(2026, 11, 26, 8, 14).toISOString()
  const ready = (slug: string) => ({ slug, state: 'ready' as const, refreshing: false })
  const chip = (name: string) => within(screen.getByRole('group', { name: 'Repos' })).getByRole('button', { name })
  const nothingNeedsYou = () => [region(ACTION), region(SESSION)].some((r) => /Nothing needs (your action|a session)\./.test(r.textContent ?? ''))

  it('orders the chips as the sources, the configuration order, not alphabetically', async () => {
    stubInbox({ needs_action: [], needs_session: [], sources: [ready('o/z'), ready('o/a'), ready('o/m')] })
    renderStacks()
    await loaded()
    const names = within(screen.getByRole('group', { name: 'Repos' })).getAllByRole('button').map((b) => b.textContent)
    expect(names.filter((n) => n?.startsWith('o/'))).toEqual(['o/z', 'o/a', 'o/m'])
  })

  it('offers every repo of the sources, also one without items', async () => {
    stubInbox({ needs_action: [{ ...base, repo: 'o/a' }], needs_session: [], sources: [ready('o/a'), ready('o/b')] })
    renderStacks()
    await loaded()
    expect(chip('o/b').getAttribute('aria-pressed')).toBe('true')
  })

  it('a repo switched off stays a chip although the answer has no items of it, and is asked as hidden', async () => {
    const fetch = stubInbox({ needs_action: [{ ...base, repo: 'o/a' }, { ...base, repo: 'o/b', number: 2 }], needs_session: [], sources: [ready('o/a'), ready('o/b')] })
    renderStacks()
    await loaded()
    fireEvent.click(chip('o/b'))
    await waitFor(() => expect(fetch.mock.calls.map((c) => c[0])).toContain('/api/inbox?hidden=o%2Fb'))
    await waitFor(() => expect(within(region(ACTION)).getByTitle('1 item')).toBeTruthy())
    expect(chip('o/b').getAttribute('aria-pressed')).toBe('false')
  })

  it('[UI-16] a failed repo with data gets one line above the stacks with the time of its data', async () => {
    stubInbox({
      needs_action: [{ ...base, repo: 'o/a', title: 'Still here' }],
      needs_session: [],
      sources: [{ slug: 'o/a', state: 'failed', refreshing: false, built_at: AT, error: 'forge GET: deadline exceeded' }, ready('o/b')],
    })
    renderStacks()
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toMatch(/^o\/a: refresh failed, showing data from 08:14\. forge GET: deadline exceeded/)
    expect(screen.getAllByRole('alert')).toHaveLength(1)
    expect(alert.compareDocumentPosition(region(ACTION)) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(within(region(ACTION)).getByRole('link', { name: 'Still here' })).toBeTruthy()
  })

  it('[UI-16] a failed repo without data gets its error without a time', async () => {
    stubInbox({ needs_action: [], needs_session: [], sources: [{ slug: 'o/a', state: 'failed', refreshing: false, error: 'no token' }, ready('o/b')] })
    renderStacks()
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toMatch(/^o\/a: no token/)
    expect(alert.textContent).not.toMatch(/showing data from/)
  })

  it('[UI-15] a loading repo gets a loading line', async () => {
    stubInbox({ needs_action: [], needs_session: [], sources: [{ slug: 'o/a', state: 'loading', refreshing: false }, ready('o/b')] })
    renderStacks()
    expect((await screen.findByText('o/a: loading…')).closest('[role="status"]')).not.toBeNull()
  })

  it('[UI-15] the loading line of a repo goes at once when that repo is switched off', async () => {
    let calls = 0
    const body = { needs_action: [], needs_session: [], sources: [{ slug: 'o/a', state: 'loading' as const, refreshing: false }, ready('o/b')] }
    vi.stubGlobal('fetch', vi.fn().mockImplementation((url: string) => (calls++ === 0 ? reply(answer(body, url)) : new Promise<Response>(() => {}))))
    renderStacks()
    await screen.findByText('o/a: loading…')
    // The new answer never comes: the earlier one stays on screen, without the line of o/a.
    fireEvent.click(chip('o/a'))
    expect(screen.queryByText('o/a: loading…')).toBeNull()
  })

  it('an empty stack says nothing needs you once every requested repo is ready', async () => {
    stubInbox({ needs_action: [], needs_session: [], sources: [ready('o/a'), ready('o/b')] })
    renderStacks()
    await loaded()
    expect(nothingNeedsYou()).toBe(true)
  })

  it.each([
    ['loading', { state: 'loading', refreshing: false }],
    ['refreshing', { state: 'ready', refreshing: true, built_at: AT }],
    ['failed', { state: 'failed', refreshing: false, error: 'boom' }],
    ['failed with data', { state: 'failed', refreshing: false, built_at: AT, error: 'boom' }],
  ])('[UI-16] an empty stack never says nothing needs you while a requested repo is %s', async (_n, source) => {
    stubInbox({ needs_action: [], needs_session: [], sources: [ready('o/a'), { slug: 'o/b', ...source }] })
    renderStacks()
    await screen.findByText(/^o\/b: /)
    await loaded()
    expect(nothingNeedsYou()).toBe(false)
    expectEmptyState(region(ACTION), { what: /Nothing yet in the repos read so far/, next: /named above the stacks/ })
  })

  it('[UI-16] an empty stack never says nothing needs you when no repo is requested', async () => {
    localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['o/a', 'o/b'] }))
    stubInbox({ needs_action: [], needs_session: [], sources: [ready('o/a'), ready('o/b')] })
    renderStacks()
    await loaded()
    await waitFor(() => expect(chip('o/a').getAttribute('aria-pressed')).toBe('false'))
    expect(nothingNeedsYou()).toBe(false)
    expectEmptyState(region(ACTION), { what: /No repo selected/, next: /Repos filter/ })
  })

  it('[UI-16] an empty stack never says nothing needs you while the server reports no repo', async () => {
    stubInbox({ needs_action: [], needs_session: [], sources: [] })
    renderStacks()
    await loaded()
    expect(nothingNeedsYou()).toBe(false)
    expectEmptyState(region(ACTION), { what: /No repos configured/, next: /\[dispatch\] in host\.toml/ })
  })
})

describe('InboxTab', () => {
  it('puts the Machine strip above the stacks', async () => {
    stubInbox({ needs_action: [], needs_session: [] })
    const client = newQueryClient()
    clients.push(client)
    render(
      <QueryClientProvider client={client}>
        <InboxTab />
      </QueryClientProvider>,
    )
    const machine = screen.getByRole('region', { name: 'Machine' })
    const action = region(ACTION)
    expect(machine.compareDocumentPosition(action) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })
})

describe('Contradictions', () => {
  const f = { rule: 'blocker-open', issue: 9, repo: 'o/r', reason: 'De blocker is dicht.', fix: 'lighthouse unblock 9' }

  it('shows a finding with its issue, rule, reason and a copyable fix, as the third panel next to Needs session', async () => {
    stubInbox({ needs_action: [], needs_session: [{ ...base }], contradictions: [f] })
    renderStacks()
    await loaded()
    const stack = region(/^Contradictions$/)
    expect(within(stack).getByRole('link', { name: 'o/r#9' })).toBeTruthy()
    expect(within(stack).getByText('blocker-open')).toBeTruthy()
    expect(within(stack).getByText('De blocker is dicht.')).toBeTruthy()
    expect(within(stack).getByText('lighthouse unblock 9').tagName).toBe('CODE')
    expect(within(stack).getByRole('button', { name: 'Copy command' })).toBeTruthy()
  })

  it('shows no code block for a finding without a fix', async () => {
    stubInbox({ needs_action: [], needs_session: [{ ...base }], contradictions: [{ ...f, fix: '' }] })
    renderStacks()
    await loaded()
    const stack = region(/^Contradictions$/)
    expect(within(stack).queryByRole('button', { name: 'Copy command' })).toBeNull()
    expect(stack.querySelector('code')).toBeNull()
  })

  it('renders nothing without findings, also with null arrays', async () => {
    stubInbox({ needs_action: [], needs_session: [], contradictions: null, contradictions_unchecked: null })
    renderStacks()
    await loaded()
    expect(screen.queryByRole('region', { name: /^Contradictions$/ })).toBeNull()
    expect(screen.queryByText(/niet gecontroleerd/)).toBeNull()
  })

  it('shows an unchecked rule as a line without a stack', async () => {
    stubInbox({ needs_action: [], needs_session: [{ ...base }], contradictions_unchecked: [{ repo: 'o/r', rule: 'blocker-open', reason: 'forge onbereikbaar' }] })
    renderStacks()
    await loaded()
    expect(screen.getByText(/niet gecontroleerd: blocker-open — forge onbereikbaar/)).toBeTruthy()
    expect(screen.queryByRole('region', { name: /^Contradictions$/ })).toBeNull()
  })

  it('hides the findings of a repo that is switched off', async () => {
    stubInbox({ needs_action: [{ ...base, repo: 'o/a' }, { ...base, repo: 'o/b' }], needs_session: [], contradictions: [{ ...f, repo: 'o/a' }] })
    localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['o/a'] }))
    renderStacks()
    await loaded()
    expect(screen.queryByRole('region', { name: /^Contradictions$/ })).toBeNull()
  })
})

describe('Stacks answering', () => {
  const ROLE_OFF = /^Antwoorden vanuit de UI staat uit/
  const question = { ...base, number: 7, question: 'A or B?', question_id: 80, need: 'decide', options: [['A', 'B']] }
  const notice = () => screen.queryByText(ROLE_OFF)

  it('with the role a question in Needs action gets enabled answer buttons and no notice', async () => {
    stubInbox({ needs_action: [question], needs_session: [], answer_role: { ok: true, login: 'bot', reason: '' } })
    renderStacks()
    await loaded()
    expect(within(region(ACTION)).getByRole('button', { name: 'A' }).hasAttribute('disabled')).toBe(false)
    expect(notice()).toBeNull()
  })

  it('[UI-16] without the role a notice above the stacks gives the reason and every answer button is disabled', async () => {
    stubInbox({ needs_action: [question], needs_session: [], answer_role: { ok: false, login: 'bot', reason: 'de rol van de token wordt nog gecontroleerd' } })
    renderStacks()
    await loaded()
    const line = await screen.findByText(ROLE_OFF)
    expect(line.closest('[role="status"]')?.textContent).toMatch(/de rol van de token wordt nog gecontroleerd/)
    expect(line.compareDocumentPosition(region(ACTION)) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(within(region(ACTION)).getByRole('button', { name: 'A' }).hasAttribute('disabled')).toBe(true)
  })

  it('an answer without answer_role counts as answering off', async () => {
    stubInbox({ needs_action: [question], needs_session: [] })
    renderStacks()
    await loaded()
    expect(await screen.findByText(ROLE_OFF)).toBeTruthy()
    expect(within(region(ACTION)).getByRole('button', { name: 'A' }).hasAttribute('disabled')).toBe(true)
  })

  it('a role that comes in later switches the buttons on', async () => {
    stubInbox({ needs_action: [question], needs_session: [], answer_role: { ok: false, login: '', reason: 'de rol van de token wordt nog gecontroleerd' } })
    const client = renderStacks()
    await screen.findByText(ROLE_OFF)
    stubInbox({ needs_action: [question], needs_session: [], answer_role: { ok: true, login: 'bot', reason: '' } })
    await act(() => client.refetchQueries({ queryKey: queryKeys.inbox }))
    await waitFor(() => expect(notice()).toBeNull())
    expect(within(region(ACTION)).getByRole('button', { name: 'A' }).hasAttribute('disabled')).toBe(false)
  })

  it('Needs session gets no answer controls', async () => {
    stubInbox({ needs_action: [], needs_session: [{ ...base, title: 'Plain' }], answer_role: { ok: true, login: 'bot', reason: '' } })
    renderStacks()
    await loaded()
    expect(within(region(SESSION)).queryByRole('button')).toBeNull()
  })
})
