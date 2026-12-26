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

function stubInbox(body: unknown, status = 200) {
  const fetch = vi.fn().mockImplementation((url: string) => (url === '/api/inbox' ? reply(body, status) : new Promise<Response>(() => {})))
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
  blocked_by: [],
  prio_weight: 0,
}

const region = (name: RegExp) => screen.getByRole('region', { name })
const ACTION = /^Needs action$/
const SESSION = /^Needs session$/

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
    stubInbox({ needs_action: [], needs_session: [] })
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

  it('a repo stored as hidden that has no items any more does not hide a new repo', async () => {
    localStorage.setItem('lighthouse.inbox', JSON.stringify({ hidden: ['o/gone'] }))
    stubInbox(two)
    renderStacks()
    await loaded()
    expect(within(region(SESSION)).getByTitle('2 items')).toBeTruthy()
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

describe('Needs session outside the milestone focus', () => {
  const session = (repo: string, number: number, title: string) => ({ ...base, repo, number, title })

  it('counts what the focus leaves out under the stack', async () => {
    stubInbox({ needs_action: [], needs_session: [session('o/a', 1, 'In focus')], needs_session_hidden: [{ repo: 'o/a', count: 4 }] })
    renderStacks()
    await loaded()
    expect(within(region(SESSION)).getByText(/^4 more outside the milestone focus/)).toBeTruthy()
    expect(within(region(SESSION)).getByTitle('1 item')).toBeTruthy()
  })

  it('shows no note when nothing is left out', async () => {
    stubInbox({ needs_action: [], needs_session: [session('o/a', 1, 'In focus')], needs_session_hidden: [] })
    renderStacks()
    await loaded()
    expect(within(region(SESSION)).queryByText(/outside the milestone focus/)).toBeNull()
  })

  it('[UI-16] a stack the focus emptied says so, never that nothing needs a session', async () => {
    stubInbox({ needs_action: [], needs_session: [], needs_session_hidden: [{ repo: 'o/a', count: 2 }] })
    renderStacks()
    await loaded()
    expectEmptyState(region(SESSION), { what: /milestones in focus/, next: /priority/ })
    expect(region(SESSION).textContent).not.toMatch(/^Nothing needs a session\.$/m)
  })

  it('the repo filter offers a repo with only hidden issues and leaves its count out when off', async () => {
    stubInbox({
      needs_action: [],
      needs_session: [session('o/a', 1, 'A')],
      needs_session_hidden: [
        { repo: 'o/a', count: 1 },
        { repo: 'o/b', count: 3 },
      ],
    })
    renderStacks()
    await loaded()
    expect(within(region(SESSION)).getByText(/^4 more/)).toBeTruthy()
    fireEvent.click(within(screen.getByRole('group', { name: 'Repos' })).getByRole('button', { name: 'o/b' }))
    expect(within(region(SESSION)).getByText(/^1 more/)).toBeTruthy()
  })

  it('a stored choice for the only repo left never hides its count', async () => {
    localStorage.setItem('lighthouse.inbox', JSON.stringify({ hidden: ['o/a'] }))
    stubInbox({ needs_action: [], needs_session: [], needs_session_hidden: [{ repo: 'o/a', count: 2 }] })
    renderStacks()
    await loaded()
    expect(within(region(SESSION)).getByText(/^2 more outside the milestone focus/)).toBeTruthy()
    expectEmptyState(region(SESSION), { what: /milestones in focus/, next: /priority/ })
  })

  it('[UI-16] a selected repo with only issues outside the focus gets the focus text, not the filter text', async () => {
    stubInbox({
      needs_action: [],
      needs_session: [session('o/b', 2, 'B')],
      needs_session_hidden: [{ repo: 'o/a', count: 3 }],
    })
    renderStacks()
    await loaded()
    fireEvent.click(within(screen.getByRole('group', { name: 'Repos' })).getByRole('button', { name: 'o/b' }))
    expectEmptyState(region(SESSION), { what: /milestones in focus/, next: /priority/ })
    expect(region(SESSION).textContent).not.toMatch(/Nothing in the selected repos/)
  })
})
