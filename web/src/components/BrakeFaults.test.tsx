import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { newQueryClient, queryKeys } from '@/lib/queries'
import { formatDuration } from '@/lib/duration'
import { BrakeFaults } from './BrakeFaults'
import { expectEmptyState } from '@/test/emptyError'
import { roleClass } from './role'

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

function renderWithClient(ui: React.ReactElement) {
  client = newQueryClient()
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
}

const open = {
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
const staleOpen = {
  ...open,
  id: 2,
  brake: 'markers',
  node: 'n1',
  node_name: 'Node One',
  reason: 'markers not readable: boom',
  stale: true,
}
const recovered = {
  ...open,
  id: 3,
  brake: 'memory',
  reason: 'memory: MemAvailable not measured',
  ended_at: '2026-12-08T12:03:00Z',
  checked_at: '2026-12-08T12:03:00Z',
}

describe('formatDuration', () => {
  it('formats seconds, minutes, hours with minutes and days', () => {
    expect(formatDuration(59_000)).toBe('59 s')
    expect(formatDuration(5 * 60_000)).toBe('5 min')
    expect(formatDuration((2 * 60 + 3) * 60_000)).toBe('2 h 3 min')
    expect(formatDuration(3 * 3600_000)).toBe('3 h')
    expect(formatDuration((26 * 60 + 5) * 60_000)).toBe('1 d 2 h')
    expect(formatDuration(48 * 3600_000)).toBe('2 d')
  })
})

describe('BrakeFaults', () => {
  it('open row has no button', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ faults: [open] })))
    renderWithClient(<BrakeFaults />)
    const region = await screen.findByRole('region', { name: 'Brake faults' })
    expect(region.id).toBe('brake-faults')
    const row = within(region).getByRole('listitem')
    expect(within(row).getByText(/usage closed since 2026-12-08T10:00:00Z \(\d/)).toBeTruthy()
    expect(within(row).getByText('usage not measured')).toBeTruthy()
    expect(within(row).getByText('last checked 2026-12-08T10:45:00Z')).toBeTruthy()
    expect(within(row).queryByRole('button')).toBeNull()
    expect(within(row).queryByText('tick stalled')).toBeNull()
    expect(row.className).toContain('text-destructive')
    const label = within(row).getByText('Brake closed')
    expect(label.className).toContain('bg-error-container')
    expect(label.className).toContain('text-on-error-container')
    expect(row.className).not.toContain('text-muted-foreground')
    expect(region.querySelector('[data-role]')?.getAttribute('data-role')).toBe('error')
  })

  it('stale open row shows "tick stalled" and a Mark seen button', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ faults: [staleOpen] })))
    renderWithClient(<BrakeFaults />)
    const row = (await screen.findByText(/markers on Node One closed since/)).closest('li') as HTMLElement
    expect(within(row).getByText('tick stalled')).toBeTruthy()
    expect(within(row).getByRole('button', { name: 'Mark seen' })).toBeTruthy()
  })

  it('recovered row shows "recovered at" and a Mark seen button', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ faults: [recovered] })))
    renderWithClient(<BrakeFaults />)
    const row = (await screen.findByText('memory recovered at 2026-12-08T12:03:00Z after 2 h 3 min')).closest(
      'li',
    ) as HTMLElement
    expect(within(row).getByText('memory: MemAvailable not measured')).toBeTruthy()
    expect(within(row).getByRole('button', { name: 'Mark seen' })).toBeTruthy()
    expect(within(row).queryByText(/last checked/)).toBeNull()
    expect(row.className).toContain('text-muted-foreground')
    expect(within(row).queryByText('Brake closed')).toBeNull()
    expect(row.className).not.toContain('text-destructive')
    // A recovered brake is a success: a done label with words; the panel asks for nothing.
    expect(within(row).getByText('Recovered').className).toContain(roleClass('done'))
    const region = screen.getByRole('region', { name: 'Brake faults' })
    expect(region.querySelector('[data-role]')?.getAttribute('data-role')).toBe('neutral')
  })

  it('empty list renders nothing', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ faults: [] })))
    const { container } = renderWithClient(<BrakeFaults />)
    await waitFor(() => expect(client?.getQueryState(queryKeys.brakeFaults)?.status).toBe('success'))
    expect(container.innerHTML).toBe('')
  })

  it('renders nothing while loading without alwaysShow', () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise<Response>(() => {})))
    const { container } = renderWithClient(<BrakeFaults />)
    expect(container.innerHTML).toBe('')
  })

  it('with alwaysShow an empty list shows the empty state', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ faults: [] })))
    renderWithClient(<BrakeFaults alwaysShow />)
    const region = await screen.findByRole('region', { name: 'Brake faults' })
    await waitFor(() => expect(within(region).queryByText('Loading…')).toBeNull())
    expectEmptyState(region, { what: /No brake faults\./, next: /appears here/ })
  })

  it('with alwaysShow a failed refetch of an empty list shows the error, not the empty state', async () => {
    let status = 200
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation(() => Promise.resolve(status === 200 ? json({ faults: [] }) : json({ detail: 'db closed' }, 500))),
    )
    renderWithClient(<BrakeFaults alwaysShow />)
    const region = await screen.findByRole('region', { name: 'Brake faults' })
    await within(region).findByText('No brake faults.')
    status = 500
    await act(() => client?.refetchQueries({ queryKey: queryKeys.brakeFaults }))
    expect((await within(region).findByRole('alert')).textContent).toBe(
      'Brake faults unavailable: db closed — reload the page to retry',
    )
    expect(within(region).queryByText('No brake faults.')).toBeNull()
  })

  it('with alwaysShow it shows the loading state while loading', () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise<Response>(() => {})))
    renderWithClient(<BrakeFaults alwaysShow />)
    const region = screen.getByRole('region', { name: 'Brake faults' })
    expect(within(region).getByText('Loading…')).toBeTruthy()
  })

  it('Mark seen posts the id of the row and drops it from the answer', async () => {
    const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) =>
      Promise.resolve(
        url === '/api/brake/seen' && init?.method === 'POST'
          ? json({ faults: [open] })
          : json({ faults: [open, recovered] }),
      ),
    )
    vi.stubGlobal('fetch', fetchMock)
    renderWithClient(<BrakeFaults />)
    const row = (await screen.findByText(/memory recovered at/)).closest('li') as HTMLElement
    fireEvent.click(within(row).getByRole('button', { name: 'Mark seen' }))
    await waitFor(() => expect(screen.queryByText(/memory recovered at/)).toBeNull())
    const posts = fetchMock.mock.calls.filter(([url]) => url === '/api/brake/seen')
    expect(posts).toHaveLength(1)
    const [, init] = posts[0] as [string, RequestInit]
    expect(JSON.parse(init.body as string)).toEqual({ id: 3 })
  })

  it('mark error is shown in an alert', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((url: string) =>
        Promise.resolve(url === '/api/brake/seen' ? json({ detail: 'still open' }, 422) : json({ faults: [recovered] })),
      ),
    )
    renderWithClient(<BrakeFaults />)
    fireEvent.click(await screen.findByRole('button', { name: 'Mark seen' }))
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toBe('Mark seen failed: still open — try again')
  })

  it('shows an alert when the list is unavailable', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ detail: 'db closed' }, 500)))
    renderWithClient(<BrakeFaults />)
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toBe('Brake faults unavailable: db closed — reload the page to retry')
  })
})
