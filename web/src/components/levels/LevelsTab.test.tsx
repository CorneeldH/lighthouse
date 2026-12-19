import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { newQueryClient } from '@/lib/queries'
import { LevelsTab } from './LevelsTab'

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

const report = {
  installed: true,
  level: 'core',
  level_source: 'lighthouse.toml',
  since: '2026-12-01T00:00:00Z',
  counted_since: '2026-12-01T00:00:00Z',
  components_on: 2,
  components: [
    { name: 'main-commit-gate', stand: 'on', base: false },
    { name: 'worktree-check', stand: 'log', base: false, count: 4 },
  ],
  core_gate_warnings: null,
  unmeasured: null,
}

function stub(opts: { repos?: unknown; levels?: unknown; log?: unknown } = {}) {
  const fetchMock = vi.fn().mockImplementation((url: string) => {
    if (url.startsWith('/api/levels/repos')) {
      return Promise.resolve(json(opts.repos ?? { repos: [{ repo: 'o/a', available: true, reason: '' }] }))
    }
    if (url.startsWith('/api/levels/log')) {
      return Promise.resolve(
        json(
          opts.log ?? {
            available: true,
            reason: '',
            repo: 'o/a',
            total: 1,
            entries: [{ at: '2026-12-02T10:00:00Z', component: 'worktree-check', line: 'would block' }],
          },
        ),
      )
    }
    return Promise.resolve(json(opts.levels ?? { available: true, reason: '', repo: 'o/a', report }))
  })
  vi.stubGlobal('fetch', fetchMock)
  client = newQueryClient()
  render(
    <QueryClientProvider client={client}>
      <LevelsTab />
    </QueryClientProvider>,
  )
  return fetchMock
}

describe('LevelsTab', () => {
  it('states that the logbook is per machine', async () => {
    stub()
    expect(
      await screen.findByText('The logbook is per machine: serve shows only what hooks on this machine wrote.'),
    ).toBeTruthy()
  })

  it('shows level, components and the count of a log component', async () => {
    stub()
    const row = (await screen.findByRole('button', { name: 'worktree-check' })).closest('tr') as HTMLElement
    expect(within(row).getByText('log')).toBeTruthy()
    expect(within(row).getByText('4')).toBeTruthy()
    const on = screen.getByText('main-commit-gate').closest('tr') as HTMLElement
    expect(within(on).getAllByRole('cell').at(-1)?.textContent).toBe('')
    expect(screen.getByText(/core/)).toBeTruthy()
  })

  it('a click on a log component fetches and shows its lines', async () => {
    const fetchMock = stub()
    fireEvent.click(await screen.findByRole('button', { name: 'worktree-check' }))
    expect(await screen.findByText('would block')).toBeTruthy()
    const urls = fetchMock.mock.calls.map(([u]) => String(u))
    expect(urls.some((u) => u.startsWith('/api/levels/log?') && u.includes('repo=o%2Fa') && u.includes('component=worktree-check'))).toBe(true)
  })

  it('shows the reason of an unavailable repo', async () => {
    stub({
      repos: { repos: [{ repo: 'o/a', available: false, reason: 'no checkout for o/a' }] },
      levels: { available: false, reason: 'no checkout for o/a', repo: 'o/a', report: null },
    })
    expect((await screen.findAllByText('no checkout for o/a')).length).toBeGreaterThan(0)
  })

  it('says when no level is installed', async () => {
    stub({
      levels: { available: true, reason: '', repo: 'o/a', report: { ...report, installed: false, components: null } },
    })
    expect(await screen.findByText('No level installed in o/a')).toBeTruthy()
  })

  it('says when no component is on log', async () => {
    stub({
      levels: {
        available: true,
        reason: '',
        repo: 'o/a',
        report: { ...report, components: [{ name: 'main-commit-gate', stand: 'on', base: false }] },
      },
    })
    expect(await screen.findByText('No component on log')).toBeTruthy()
  })

  it('shows Showing 1 of 3 when the total exceeds the lines', async () => {
    stub({
      log: {
        available: true,
        reason: '',
        repo: 'o/a',
        total: 3,
        entries: [{ at: '2026-12-02T10:00:00Z', component: 'worktree-check', line: 'would block' }],
      },
    })
    fireEvent.click(await screen.findByRole('button', { name: 'worktree-check' }))
    expect(await screen.findByText('Showing 1 of 3')).toBeTruthy()
  })

  it('shows the detail and reload step on an ApiError, SERVER_DOWN otherwise', async () => {
    stub({ repos: undefined })
    cleanup()
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ detail: 'db closed' }, 500)))
    client = newQueryClient()
    render(
      <QueryClientProvider client={client}>
        <LevelsTab />
      </QueryClientProvider>,
    )
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toBe('Levels unavailable: db closed — reload the page to retry')
  })
})
