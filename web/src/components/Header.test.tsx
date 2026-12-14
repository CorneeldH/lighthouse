import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { fetchQuestions } from '@/lib/api'
import { newQueryClient, queryKeys } from '@/lib/queries'
import { Header } from './Header'

const clients: ReturnType<typeof newQueryClient>[] = []

function renderHeader() {
  const client = newQueryClient()
  clients.push(client)
  render(
    <QueryClientProvider client={client}>
      <Header />
    </QueryClientProvider>,
  )
  return client
}

function json(body: string, status = 200): Response {
  return new Response(body, { status, headers: { 'Content-Type': 'application/json' } })
}

afterEach(() => {
  cleanup()
  clients.splice(0).forEach((c) => c.clear())
  vi.unstubAllGlobals()
})

describe('Header', () => {
  it('shows the version', async () => {
    const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(json('{"version":"1.2.3"}')))
    vi.stubGlobal('fetch', fetchMock)

    renderHeader()

    expect(await screen.findByText('1.2.3')).toBeTruthy()
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('lighthouse')
    expect(fetchMock).toHaveBeenCalledWith('/api/health', expect.anything())
  })

  it('names the version badge for a screen reader', async () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => Promise.resolve(json('{"version":"1.2.3"}'))))

    renderHeader()

    expect((await screen.findByText('1.2.3')).textContent).toBe('version 1.2.3')
  })

  it('[UI-27] announces refreshing, not the age that changes every minute', async () => {
    let release: () => void = () => {}
    let calls = 0
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation(() => {
        calls++
        if (calls === 1) return Promise.resolve(json('{"version":"1.2.3"}'))
        return new Promise<Response>((resolve) => {
          release = () => resolve(json('{"version":"1.2.3"}'))
        })
      }),
    )
    renderHeader()

    expect((await screen.findByText(/^updated /)).closest('[aria-live]')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))
    expect((await screen.findByText('refreshing…')).closest('[aria-live]')).not.toBeNull()
    release()
  })

  it('warns about a stale embedded UI', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation(() =>
        Promise.resolve(json('{"version":"dev","ui_commit":"abc","ui_status":"stale"}')),
      ),
    )

    renderHeader()

    expect((await screen.findByRole('alert')).textContent).toContain('Oude web-UI')
  })

  it.each([
    ['ok', '{"version":"dev","ui_commit":"abc","ui_status":"ok"}'],
    ['unknown', '{"version":"dev","ui_commit":"","ui_status":"unknown"}'],
    ['release', '{"version":"1.2.3","ui_commit":"","ui_status":"release"}'],
    ['an old body', '{"version":"1.2.3"}'],
  ])('shows no banner for %s', async (_name, body) => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => Promise.resolve(json(body))))

    renderHeader()

    await screen.findByText(/^(dev|1\.2\.3)$/)
    expect(screen.queryByText(/Oude web-UI/)).toBeNull()
  })

  it('shows an alert when fetch fails', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))

    renderHeader()

    expect((await screen.findByRole('alert')).textContent).toContain('API unreachable')
  })

  it('shows an alert on status 500 without "lighthouse undefined"', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response('{"title":"Internal Server Error","status":500,"detail":"boom"}', {
          status: 500,
          headers: { 'Content-Type': 'application/problem+json' },
        }),
      ),
    )

    renderHeader()

    expect((await screen.findByRole('alert')).textContent).toContain('API unreachable')
    expect(screen.queryByText(/undefined/)).toBeNull()
  })

  it('shows Refreshing… and is disabled until the refetch settles', async () => {
    let release: () => void = () => {}
    let calls = 0
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) => {
        if (url !== '/api/health') return Promise.resolve(json('{"runs":[],"deferred":[]}'))
        calls++
        if (calls === 1) return Promise.resolve(json('{"version":"1.2.3"}'))
        return new Promise<Response>((resolve) => {
          release = () => resolve(json('{"version":"1.2.3"}'))
        })
      }),
    )
    renderHeader()
    await screen.findByText('1.2.3')

    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    const busy = await screen.findByRole('button', { name: 'Refreshing…' })
    expect((busy as HTMLButtonElement).disabled).toBe(true)
    expect(busy.getAttribute('aria-busy')).toBe('true')
    release()
    const idle = await screen.findByRole('button', { name: 'Refresh' })
    expect((idle as HTMLButtonElement).disabled).toBe(false)
  })

  it('refetches every query in the client on Refresh', async () => {
    const fetchMock = vi.fn().mockImplementation((url: string) =>
      Promise.resolve(url === '/api/health' ? json('{"version":"1.2.3"}') : json('[]')),
    )
    vi.stubGlobal('fetch', fetchMock)
    const client = renderHeader()
    await client.prefetchQuery({
      queryKey: queryKeys.questions,
      queryFn: ({ signal }) => fetchQuestions(signal),
    })
    await screen.findByText('1.2.3')
    const count = (path: string) => fetchMock.mock.calls.filter((c) => c[0] === path).length
    expect(count('/api/questions')).toBe(1)
    expect(count('/api/health')).toBe(1)

    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    await vi.waitFor(() => expect(count('/api/questions')).toBe(2))
    await vi.waitFor(() => expect(count('/api/health')).toBe(2))
  })

  it('shows no tick, even with runs', async () => {
    const ago = (ms: number) => new Date(Date.now() - ms - 30_000).toISOString()
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) =>
        Promise.resolve(
          url === '/api/runs'
            ? json(JSON.stringify({ runs: [{ repo: 'o/a', issue: 3, at: ago(2 * 60_000) }], deferred: [] }))
            : json('{"version":"1.2.3"}'),
        ),
      ),
    )

    const client = renderHeader()
    // The header no longer reads runs; seed them so the cache holds runs anyway.
    client.setQueryData(queryKeys.runs, { runs: [{ repo: 'o/a', issue: 3, at: ago(2 * 60_000) }], deferred: [] })

    await screen.findByText('1.2.3')
    expect(screen.queryByText(/tick/)).toBeNull()
  })

  it('contains the theme group', () => {
    renderHeader()
    expect(screen.getByRole('group', { name: 'Theme' })).toBeTruthy()
  })

  it('sits on surface-container-low without a bottom border or navy', () => {
    renderHeader()
    const header = screen.getByRole('banner')
    expect(header.className).toContain('bg-surface-container-low')
    expect(header.className).not.toMatch(/border-b|lh-navy|lh-yellow/)
  })

  it('has a brand-mark dot before the wordmark', () => {
    renderHeader()
    const dot = screen.getByRole('heading', { level: 1 }).querySelector('[data-testid="brand-dot"]')
    expect(dot?.className).toContain('bg-brand-mark')
    expect(dot?.getAttribute('aria-hidden')).toBe('true')
  })

  it('makes the refresh button tonal', () => {
    renderHeader()
    const cls = screen.getByRole('button', { name: 'Refresh' }).className
    expect(cls).toContain('bg-surface-container-high')
    expect(cls).toContain('hover:')
    expect(cls).not.toContain('lh-yellow')
  })
})
