// Class: pure-logic (which repo the Intent tab shows). At risk: the options of the picker, the repo
// asked of the server, the start and fallback choice, and what is written to localStorage.
import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SERVER_DOWN } from '@/lib/api'
import { newQueryClient } from '@/lib/queries'
import { expectEmptyState } from '@/test/emptyError'
import { IntentTab } from './IntentTab'

let client: ReturnType<typeof newQueryClient> | undefined

beforeEach(() => {
  localStorage.clear()
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
})
afterEach(() => {
  cleanup()
  client?.clear()
  client = undefined
  vi.unstubAllGlobals()
  localStorage.clear()
})

const json = (body: unknown, status = 200) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': status === 200 ? 'application/json' : 'application/problem+json' } }))

// `priorities: null` is a forge that fails; `levels: null` a level read that fails, with `levelsDetail`, `'gone'` one the server never answers.
function stub({ priorities = ['a/x', 'a/y'], levels = ['a/x', 'a/y'], levelsDetail = 'levels down' }: { priorities?: string[] | null; levels?: string[] | 'gone' | null; levelsDetail?: string } = {}) {
  const fetch = vi.fn().mockImplementation((url: string) => {
    if (url.startsWith('/api/levels/repos')) {
      if (levels === 'gone') return Promise.reject(new TypeError('fetch failed'))
      if (levels === null) return json({ detail: levelsDetail }, 500)
      return json({ repos: levels.map((repo) => ({ repo, available: true, reason: '' })) })
    }
    if (url.startsWith('/api/priorities')) {
      if (priorities === null) return json({ detail: 'forge down' }, 502)
      const sources = priorities.map((slug) => ({ slug, state: 'ready', refreshing: false }))
      return json({ repos: priorities.map((slug) => ({ slug, issues: [], milestones: [] })), runs: [], sources })
    }
    return new Promise<Response>(() => {})
  })
  vi.stubGlobal('fetch', fetch)
  client = newQueryClient()
  render(
    <QueryClientProvider client={client}>
      <IntentTab />
    </QueryClientProvider>,
  )
  return fetch
}

const picker = () => screen.findByRole('combobox', { name: 'Repo' }) as Promise<HTMLSelectElement>
const options = (select: HTMLSelectElement) => [...select.options].map((o) => o.value)
const urls = (fetch: ReturnType<typeof stub>) => fetch.mock.calls.map((c) => String(c[0]))
const showsRepo = async (slug: string) => waitFor(async () => expect((await picker()).value).toBe(slug))

describe('IntentTab', () => {
  it('offers the repos of the priorities and of the level read together, each once', async () => {
    stub({ priorities: ['a/x', 'a/y'], levels: ['a/y', 'a/z'] })
    await waitFor(async () => expect(options(await picker())).toEqual(['a/x', 'a/y', 'a/z']))
  })

  it('asks the priorities for the chosen repo only, and stores the choice beside the other prefs', async () => {
    const fetch = stub({ priorities: ['a/x', 'a/y', 'a/z'], levels: [] })
    fireEvent.change(await picker(), { target: { value: 'a/y' } })
    await waitFor(() => expect(urls(fetch)).toContain('/api/priorities?hidden=a%2Fx%2Ca%2Fz'))
    fireEvent.click(await screen.findByRole('button', { name: /^Milestones/ }))
    expect(JSON.parse(localStorage.getItem('lighthouse.priorities') ?? '{}')).toMatchObject({ repo: 'a/y', view: 'milestones' })
  })

  it('starts on the first repo the Inbox filter does not hide, and leaves that filter as it was', async () => {
    const stored = JSON.stringify({ hidden: ['a/x'] })
    localStorage.setItem('lighthouse.repos', stored)
    stub()
    await showsRepo('a/y')
    fireEvent.change(await picker(), { target: { value: 'a/x' } })
    await showsRepo('a/x')
    expect(localStorage.getItem('lighthouse.repos')).toBe(stored)
  })

  it('starts on the stored repo, also when the Inbox filter hides it', async () => {
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ repo: 'a/y' }))
    localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['a/y'] }))
    stub()
    await showsRepo('a/y')
  })

  it.each([
    ['a stored repo the server no longer knows', { 'lighthouse.priorities': { repo: 'gone/z' } }],
    ['a filter that hides every repo', { 'lighthouse.repos': { hidden: ['a/x', 'a/y'] } }],
  ])('falls back to the first repo for %s', async (_name, stored) => {
    for (const [key, value] of Object.entries(stored)) localStorage.setItem(key, JSON.stringify(value))
    const fetch = stub()
    await showsRepo('a/x')
    await waitFor(() => expect(urls(fetch)).toContain('/api/priorities?hidden=a%2Fy'))
    expect(await screen.findByTestId('view-deps')).toBeTruthy()
  })

  it('shows the course of the chosen repo above its priorities', async () => {
    const fetch = stub()
    fireEvent.change(await picker(), { target: { value: 'a/y' } })
    await waitFor(() => expect(urls(fetch)).toContain('/api/direction?repo=a%2Fy'))
    const course = screen.getByRole('region', { name: 'Course' })
    const priorities = await screen.findByRole('region', { name: 'Priorities' })
    expect(course.compareDocumentPosition(priorities) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it('still offers the repos of the level read when the priorities fail', async () => {
    stub({ priorities: null, levels: ['a/x', 'a/y'] })
    expect(options(await picker())).toEqual(['a/x', 'a/y'])
    expect((await screen.findByRole('alert')).textContent).toContain('Forge unreachable: forge down')
  })

  it('[UI-16] says so when the priorities do not read the chosen repo', async () => {
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ repo: 'a/z' }))
    stub({ priorities: ['a/x'], levels: ['a/z'] })
    await screen.findByText('The priorities do not read a/z.')
    const region = screen.getByRole('region', { name: 'Priorities' })
    expectEmptyState(region, { what: /do not read a\/z/, next: /\[dispatch\] in host\.toml/ })
    expect(within(region).queryByRole('group', { name: 'View' })).toBeNull()
  })

  it('[UI-16] says so when the level read fails, and keeps the repos of the priorities', async () => {
    stub({ priorities: ['a/x'], levels: null })
    expect((await screen.findByRole('alert')).textContent).toBe('Cannot read the repo list: levels down — reload the page to retry')
    expect(options(await picker())).toEqual(['a/x'])
  })

  it('[UI-16] names the HTTP status when the level read gives no detail', async () => {
    stub({ levels: null, levelsDetail: '' })
    expect((await screen.findByRole('alert')).textContent).toBe('Cannot read the repo list: HTTP 500 — reload the page to retry')
  })

  it('[UI-16] shows the level read error when no read gives a repo', async () => {
    stub({ priorities: null, levels: null })
    await waitFor(() => expect(screen.getAllByRole('alert').map((a) => a.textContent)).toContain('Cannot read the repo list: levels down — reload the page to retry'))
  })

  it('[UI-16] says the server is unreachable when the level read gets no answer', async () => {
    stub({ levels: 'gone' })
    expect((await screen.findByRole('alert')).textContent).toBe(SERVER_DOWN)
  })
})
