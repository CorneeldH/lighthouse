import { QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { newQueryClient } from '@/lib/queries'
import type { BacklogReport, BacklogSuggestions as Suggestions } from '@/api/lighthouse'
import { BacklogSuggestions } from './BacklogSuggestions'

const RA = 'a/x'
const RB = 'b/y'
const ALERT = 'alert'
const SUGGESTIONS: Suggestions = {
  groups: [{ title: 'Export work', issues: [3, 4], reason: 'Both touch the CSV writer' }],
  fits: [{ issue: 5, milestone: 2, reason: 'Belongs with the import rework', basis: 'same area label' }],
  new_milestones: [{ title: 'Hardening', issues: [6, 7], reason: 'All about input validation' }],
  obsolete: [{ issue: 8, reason: 'The endpoint was removed' }],
}
const EMPTY: Suggestions = { groups: null, fits: null, new_milestones: null, obsolete: null }
const report = (over: Partial<BacklogReport> = {}, repo = RA): BacklogReport => ({
  repo,
  generated_at: '2027-01-02T12:30:00Z',
  running: false,
  last_error: '',
  suggestions: SUGGESTIONS,
  ...over,
})
const json = (body: unknown, status = 200) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

// The client double: one GET and one POST handler; a GET answers per repo.
let get: (repo: string) => Promise<Response>
let post: (repo: string) => Promise<Response>
// One fake clock for the whole file: react-query keeps the timer functions of the first test it runs in.
beforeAll(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true })
})
afterAll(() => {
  vi.useRealTimers()
})
beforeEach(() => {
  get = (repo) => json(report({}, repo))
  post = () => json({ running: true }, 202)
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, init?: RequestInit) => {
      if (init?.method === 'POST') return post((JSON.parse(init.body as string) as { repo: string }).repo)
      return get(new URL(url, 'http://x').searchParams.get('repo') as string)
    }),
  )
})
afterEach(() => {
  cleanup()
  vi.clearAllTimers()
  vi.unstubAllGlobals()
})

async function show(repos: string[] = [RA]) {
  const client = newQueryClient()
  render(
    <QueryClientProvider client={client}>
      <BacklogSuggestions repos={repos} />
    </QueryClientProvider>,
  )
  await act(() => vi.advanceTimersByTimeAsync(0))
}
const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
const button = () => screen.getByRole('button', { name: /Judge now|A judgment is running/ }) as HTMLButtonElement

describe('BacklogSuggestions', () => {
  it('shows the reason of every kind and when the judgment was made', async () => {
    await show()
    for (const text of ['Both touch the CSV writer', 'Belongs with the import rework', 'same area label', 'All about input validation', 'The endpoint was removed']) {
      expect(screen.getByText(new RegExp(text))).toBeTruthy()
    }
    expect(screen.getByText(/made on/)).toBeTruthy()
    expect(button().disabled).toBe(false)
    expect(button().textContent).toContain('Judge now')
  })

  it('is empty with a button before the first judgment', async () => {
    get = (repo) => json(report({ generated_at: '', suggestions: EMPTY }, repo))
    await show()
    expect(screen.getByText('No judgment yet.')).toBeTruthy()
    expect(screen.queryByText(/made on/)).toBeNull()
    expect(button().disabled).toBe(false)
  })

  it('says the first judgment is running when it runs and there is no report yet', async () => {
    get = (repo) => json(report({ generated_at: '', running: true, suggestions: EMPTY }, repo))
    await show()
    expect(screen.getByText(/The first judgment is running; the suggestions appear here when it is done\./)).toBeTruthy()
    expect(screen.queryByText('No judgment yet.')).toBeNull()
  })

  it('treats a 503 as not read yet and keeps polling until the planning is there', async () => {
    let calls = 0
    get = (repo) => (++calls === 1 ? json({ detail: 'no planning yet' }, 503) : json(report({}, repo)))
    await show()
    expect(screen.getByText(/not been read yet/)).toBeTruthy()
    expect(screen.queryByRole(ALERT)).toBeNull()
    await tick(31_000)
    expect(screen.getByText(/Both touch the CSV writer/)).toBeTruthy()
  })

  it('disables the button and says so while a judgment runs', async () => {
    get = (repo) => json(report({ running: true }, repo))
    await show()
    expect(button().disabled).toBe(true)
    expect(button().textContent).toContain('A judgment is running')
  })

  it('shows the new suggestions after a poll that says it is done, without a remount', async () => {
    let running = true
    get = (repo) => json(report(running ? { running: true, suggestions: EMPTY, generated_at: '' } : {}, repo))
    await show()
    expect(button().disabled).toBe(true)
    running = false
    await tick(2500)
    expect(screen.getByText(/Both touch the CSV writer/)).toBeTruthy()
    expect(button().disabled).toBe(false)
  })

  it('notices a judgment that began elsewhere at the slow interval', async () => {
    let running = false
    get = (repo) => json(report({ running }, repo))
    await show()
    expect(button().disabled).toBe(false)
    running = true
    await tick(31_000)
    expect(button().disabled).toBe(true)
  })

  it('starts a judgment on the click and puts the button in the running state', async () => {
    let running = false
    const posted = vi.fn(() => {
      running = true
      return json({ running: true }, 202)
    })
    post = posted
    get = (repo) => json(report({ running }, repo))
    await show()
    await act(async () => fireEvent.click(button()))
    await tick(0)
    expect(posted).toHaveBeenCalledWith(RA)
    expect(button().disabled).toBe(true)
  })

  it('a 409 on the click is the running state, not an error', async () => {
    let running = false
    post = () => {
      running = true
      return json({ detail: 'a judgment is already running' }, 409)
    }
    get = (repo) => json(report({ running }, repo))
    await show()
    await act(async () => fireEvent.click(button()))
    await tick(0)
    expect(button().disabled).toBe(true)
    expect(screen.queryByRole(ALERT)).toBeNull()
  })

  it('a 500 on the click shows the error and leaves the button active', async () => {
    post = () => json({ detail: 'database is locked' }, 500)
    await show()
    await act(async () => fireEvent.click(button()))
    await tick(0)
    expect(within(screen.getByRole(ALERT)).getByText(/database is locked/)).toBeTruthy()
    expect(button().disabled).toBe(false)
  })

  it('shows last_error as a line and keeps the old suggestions', async () => {
    get = (repo) => json(report({ last_error: 'the model answered with invalid JSON' }, repo))
    await show()
    expect(within(screen.getByRole(ALERT)).getByText(/the model answered with invalid JSON/)).toBeTruthy()
    expect(screen.getByText(/Both touch the CSV writer/)).toBeTruthy()
  })

  it('gives every repo its own panel that calls its own repo, headed with the slug', async () => {
    const asked: string[] = []
    const posted: string[] = []
    get = (repo) => {
      asked.push(repo)
      return json(report({}, repo))
    }
    post = (repo) => {
      posted.push(repo)
      return json({ running: true }, 202)
    }
    await show([RA, RB])
    expect(new Set(asked)).toEqual(new Set([RA, RB]))
    const panels = screen.getAllByRole('region', { name: /Suggestions/ })
    expect(panels.map((p) => within(p).getByRole('heading', { level: 4 }).textContent)).toEqual(['Suggestions · a/x', 'Suggestions · b/y'])
    await act(async () => fireEvent.click(within(panels[1]).getByRole('button', { name: 'Judge now' })))
    await tick(0)
    expect(posted).toEqual([RB])
  })

  it('has no repo slug in the heading with one repo', async () => {
    await show()
    expect(screen.getByRole('heading', { name: 'Suggestions' })).toBeTruthy()
  })
})
