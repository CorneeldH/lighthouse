import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { newQueryClient } from '@/lib/queries'
import { NightBlock, ParkedBlock, QueueBlock, RunningBlock } from './RunBlocks'

const LIVE = '[aria-live],[role=status]'

const run = {
  repo: 'o/a',
  issue: 3,
  title: 'Add the runs card',
  command: '/lighthouse-start-issue',
  trigger: 'board',
  profile: 'software',
  workspace_id: 'ws-3',
  started_at: '2026-11-01T09:00:00Z',
  stand: 'working',
  at: '2026-11-01T09:05:00Z',
}

const deferred = (issue: number, reason: string) => ({ repo: 'o/a', issue, title: `Deferred ${issue}`, reason, at: run.at })

const runsBody = {
  runs: [
    { ...run, state: 'open' },
    { ...run, issue: 4, state: 'parked' },
  ],
  deferred: [deferred(5, 'brake'), deferred(6, 'night')],
  workspace_url: 'http://127.0.0.1:8091',
  night: '21:00-08:00',
}

const regions = ['Running runs', 'Parked runs', 'Queue', 'Night']

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

// The refresh indicator is covered in Header.test.tsx, the tick age in inbox/MachineStrip.test.tsx.
// [UI-27] A list that is polled changes live, so its count is announced; the running time of a
// run ticks every minute and must stay outside any live region.
// Fails when: Panel drops role="status" from the count, a block stops passing announceCount, or the
// duration ends up inside an aria-live ancestor.
describe('[UI-27] live regions announce, minute tickers do not', () => {
  it('announces the count of every runs list and keeps the running time silent', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation(() =>
        Promise.resolve(new Response(JSON.stringify(runsBody), { status: 200, headers: { 'Content-Type': 'application/json' } })),
      ),
    )
    const client = newQueryClient()
    render(
      <QueryClientProvider client={client}>
        <RunningBlock />
        <ParkedBlock />
        <QueueBlock />
        <NightBlock />
      </QueryClientProvider>,
    )

    await screen.findByText('Deferred 5')
    for (const name of regions) {
      const region = screen.getByRole('region', { name })
      await waitFor(() => expect(within(region).queryByText('Loading…')).toBeNull())
      const status = within(region).getByRole('status')
      // The element itself carries the role and reads title plus count, so blocks are told apart.
      expect(status.getAttribute('role'), name).toBe('status')
      expect(status.textContent, name).toBe(`${name}: 1 item`)
    }
    const duration = within(screen.getByRole('region', { name: 'Running runs' })).getByTitle(/^running since/)
    expect(duration.closest(LIVE)).toBeNull()
    client.clear()
  })
})
