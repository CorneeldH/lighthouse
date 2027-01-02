import { QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from '@/App'
import { newQueryClient } from '@/lib/queries'
import { PrioritiesTab } from './PrioritiesTab'

const json = (body: unknown, status = 200) =>
  Promise.resolve(new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }))

const M = { number: 1, state: 'open', title: 'Alpha', url: 'https://forge/m1' }
const PRIORITIES = {
  repos: [
    {
      slug: 'a/x',
      issues: [
        { number: 1, title: 't1', url: 'u1', status: 'To do', labels: [], open_question: false, open_pr: false, blocked_by: null, milestone: M },
        { number: 2, title: 't2', url: 'u2', status: 'To do', labels: [], open_question: false, open_pr: false, blocked_by: [{ repo: 'a/x', issue: 1 }], milestone: M },
        { number: 3, title: 't3', url: 'u3', status: 'To do', labels: [], open_question: false, open_pr: false, blocked_by: null },
      ],
      milestones: [{ number: 1, title: 'Alpha', description: '', done: 0, open: 2, url: 'https://forge/m1', closed: [] }],
    },
    { slug: 'a/y', issues: [], milestones: [] },
  ],
  runs: [],
}
// Issue 3 carries blocked_external: without a relation it shows in the Blocked external block.
const WITH_EXT = {
  ...PRIORITIES,
  repos: [
    {
      ...PRIORITIES.repos[0],
      issues: PRIORITIES.repos[0].issues.map((i) => (i.number === 3 ? { ...i, labels: ['blocked_external'] } : i)),
    },
    PRIORITIES.repos[1],
  ],
}

type Source = { slug: string; state: 'off' | 'failed' | 'loading' | 'ready'; refreshing: boolean; built_at?: string; error?: string }
type Body = { repos: Array<{ slug: string }>; runs: unknown[]; sources?: Source[] }

// Answers as the server does: `sources` names every repo (by default every repo of the body,
// ready), and a repo in ?hidden= is `off` and left out of the repos.
function answer(body: Body, url: string): Body {
  const hidden = new Set(new URL(url, 'http://x').searchParams.get('hidden')?.split(',') ?? [])
  const sources = body.sources ?? body.repos.map((r): Source => ({ slug: r.slug, state: 'ready', refreshing: false }))
  const on = (slug: string) => !hidden.has(slug)
  return {
    ...body,
    repos: body.repos.filter((r) => on(r.slug)),
    sources: sources.map((src) => (on(src.slug) ? src : { slug: src.slug, state: 'off', refreshing: false })),
  }
}

function stub(priorities: () => Promise<Response>) {
  const fetch = vi.fn().mockImplementation((url: string) => {
    if (url === '/api/priorities' || url.startsWith('/api/priorities?')) {
      return priorities().then(async (r) => (r.ok ? json(answer((await r.json()) as Body, url)) : r))
    }
    if (url === '/api/questions') return json({ questions: [] })
    return new Promise<Response>(() => {})
  })
  vi.stubGlobal('fetch', fetch)
  return fetch
}

function renderTab() {
  const client = newQueryClient()
  render(
    <QueryClientProvider client={client}>
      <PrioritiesTab />
    </QueryClientProvider>,
  )
  return client
}

beforeEach(() => {
  localStorage.clear()
  // jsdom has no ResizeObserver; the milestone bar measures itself with one.
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  window.location.hash = ''
  history.replaceState(null, '', '/')
})

describe('PrioritiesTab', () => {
  it('shows Loading… while the request is pending', () => {
    stub(() => new Promise<Response>(() => {}))
    renderTab()
    expect(screen.getByText('Loading…')).toBeTruthy()
  })

  it('all repo chips start on', async () => {
    stub(() => json(PRIORITIES))
    renderTab()
    const chip = await screen.findByRole('button', { name: 'a/x' })
    expect(chip.getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByRole('button', { name: 'a/y' }).getAttribute('aria-pressed')).toBe('true')
  })

  it('shows the counts in the switcher', async () => {
    stub(() => json(PRIORITIES))
    renderTab()
    await screen.findByRole('button', { name: 'a/x' })
    expect(screen.getByRole('button', { name: /Dependencies/ }).textContent).toContain('3')
    expect(screen.getByRole('button', { name: /^Milestones/ }).textContent).toContain('1')
    expect(screen.queryByRole('button', { name: /Backlog/ })).toBeNull()
  })

  it('counts every open issue in view, loose ones included, without grey cards', async () => {
    stub(() => json(WITH_EXT))
    renderTab()
    await screen.findByRole('button', { name: 'a/x' })
    expect(screen.getByRole('button', { name: /Dependencies/ }).textContent).toContain('3')
    cleanup()
    // A blocker in a repo switched off is a grey card and does not count.
    localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'deps' }))
    localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['a/x'] }))
    stub(() => json({ ...PRIORITIES, repos: [PRIORITIES.repos[0], { ...PRIORITIES.repos[1], issues: [{ ...PRIORITIES.repos[0].issues[2], number: 9, blocked_by: [{ repo: 'a/x', issue: 1 }] }] }] }))
    renderTab()
    await screen.findByRole('button', { name: 'a/y' })
    expect(screen.getByRole('button', { name: /Dependencies/ }).textContent).toContain('1')
  })

  it('a chip toggle filters the counts and survives a remount through the prefs', async () => {
    stub(() => json(PRIORITIES))
    renderTab()
    fireEvent.click(await screen.findByRole('button', { name: 'a/x' }))
    expect(screen.getByRole('button', { name: 'a/x' }).getAttribute('aria-pressed')).toBe('false')
    expect(screen.getByRole('button', { name: /Dependencies/ }).textContent).toContain('0')
    cleanup()
    renderTab()
    expect((await screen.findByRole('button', { name: 'a/x' })).getAttribute('aria-pressed')).toBe('false')
  })

  it('the switcher swaps the view', async () => {
    stub(() => json(PRIORITIES))
    renderTab()
    await screen.findByTestId('view-deps')
    fireEvent.click(screen.getByRole('button', { name: /^Milestones/ }))
    expect(screen.getByTestId('view-milestones')).toBeTruthy()
    expect(screen.queryByTestId('view-deps')).toBeNull()
  })

  it('works with a throwing localStorage', async () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('denied')
    })
    stub(() => json(PRIORITIES))
    renderTab()
    await screen.findByTestId('view-deps')
    fireEvent.click(screen.getByRole('button', { name: /^Milestones/ }))
    expect(screen.getByTestId('view-milestones')).toBeTruthy()
  })

  it('a 502 shows the forge error in the card while the Inbox tab still renders', async () => {
    stub(() => json({ error: 'boom' }, 502))
    window.location.hash = '#priorities'
    const client = newQueryClient()
    render(
      <QueryClientProvider client={client}>
        <App />
      </QueryClientProvider>,
    )
    const alert = await screen.findByText(/Forge unreachable/)
    expect(alert.closest('[id="priorities"]')).not.toBeNull()
    fireEvent.click(screen.getByRole('tab', { name: 'Inbox' }))
    await waitFor(() => expect(document.getElementById('inbox-heading')).not.toBeNull())
    client.clear()
  })

  describe('per repo', () => {
    // 08:14 local time, so the expected clock does not depend on the time zone of the test run.
    const AT = new Date(2026, 11, 26, 8, 14).toISOString()
    const ready = (slug: string): Source => ({ slug, state: 'ready', refreshing: false })
    const region = () => screen.getByRole('region', { name: 'Priorities' })

    it('a repo switched off stays a chip although the answer has none of its items', async () => {
      localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'deps' }))
      localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['a/y'] }))
      const fetch = stub(() => json(PRIORITIES))
      renderTab()
      expect((await screen.findByRole('button', { name: 'a/y' })).getAttribute('aria-pressed')).toBe('false')
      expect(fetch.mock.calls[0][0]).toBe('/api/priorities?hidden=a%2Fy')
    })

    it('orders the repo chips as the sources, the configuration order, not alphabetically', async () => {
      stub(() => json({ ...PRIORITIES, sources: [ready('a/z'), ready('a/x'), ready('a/y')] }))
      renderTab()
      await screen.findByRole('button', { name: 'a/z' })
      const names = within(screen.getByRole('group', { name: 'Repos' })).getAllByRole('button').map((b) => b.textContent)
      expect(names.filter((n) => n?.startsWith('a/'))).toEqual(['a/z', 'a/x', 'a/y'])
    })

    it('a repo without an overview, only in the sources, is a chip and the page does not break', async () => {
      stub(() => json({ ...PRIORITIES, sources: [ready('a/x'), ready('a/y'), { slug: 'a/z', state: 'loading', refreshing: false }] }))
      renderTab()
      expect((await screen.findByRole('button', { name: 'a/z' })).getAttribute('aria-pressed')).toBe('true')
      expect(screen.getByTestId('view-deps')).toBeTruthy()
    })

    it('switching a repo off asks the server for the others', async () => {
      const fetch = stub(() => json(PRIORITIES))
      renderTab()
      fireEvent.click(await screen.findByRole('button', { name: 'a/y' }))
      await waitFor(() => expect(fetch.mock.calls.map((c) => c[0])).toContain('/api/priorities?hidden=a%2Fy'))
      fireEvent.click(screen.getByRole('button', { name: 'a/x' }))
      await waitFor(() => expect(fetch.mock.calls.map((c) => c[0])).toContain('/api/priorities?hidden=a%2Fx%2Ca%2Fy'))
    })

    it('[UI-16] a failed repo with data gets one line above the views with the time of its data', async () => {
      stub(() => json({ ...PRIORITIES, sources: [{ slug: 'a/x', state: 'failed', refreshing: false, built_at: AT, error: 'forge GET: deadline exceeded' }, ready('a/y')] }))
      renderTab()
      const alert = await within(await screen.findByRole('region', { name: 'Priorities' })).findByRole('alert')
      expect(alert.textContent).toMatch(/^a\/x: refresh failed, showing data from 08:14\. forge GET: deadline exceeded/)
      expect(within(region()).getAllByRole('alert')).toHaveLength(1)
      expect(alert.compareDocumentPosition(screen.getByTestId('view-deps')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    })

    it('[UI-16] a failed repo without data gets its error without a time', async () => {
      stub(() => json({ ...PRIORITIES, repos: [PRIORITIES.repos[0]], sources: [ready('a/x'), { slug: 'a/y', state: 'failed', refreshing: false, error: 'no token' }] }))
      renderTab()
      const alert = await within(await screen.findByRole('region', { name: 'Priorities' })).findByRole('alert')
      expect(alert.textContent).toMatch(/^a\/y: no token/)
      expect(alert.textContent).not.toMatch(/showing data from/)
    })

    it('[UI-15] a loading repo gets a loading line, which goes at once when that repo is switched off', async () => {
      let calls = 0
      stub(() => (calls++ === 0 ? json({ ...PRIORITIES, sources: [ready('a/x'), { slug: 'a/y', state: 'loading', refreshing: false }] }) : new Promise<Response>(() => {})))
      renderTab()
      expect((await screen.findByText('a/y: loading…')).closest('[role="status"]')).not.toBeNull()
      // The new answer never comes: the earlier one stays on screen, without the line of a/y.
      fireEvent.click(screen.getByRole('button', { name: 'a/y' }))
      expect(screen.queryByText('a/y: loading…')).toBeNull()
    })

    // The empty text each view gives when it has nothing: a claim that is false while a repo loads.
    const viewEmpty: Record<string, () => boolean> = {
      deps: () => screen.queryByText('No open issues in view.') !== null,
      milestones: () => screen.queryByText('No open milestones.') !== null,
      status: () => screen.queryAllByTestId('status-empty').length > 0,
    }
    const unsettled: Record<string, Source> = {
      loading: { slug: 'a/x', state: 'loading', refreshing: false },
      failed: { slug: 'a/x', state: 'failed', refreshing: false, error: 'forge GET: deadline exceeded' },
      refreshing: { slug: 'a/x', state: 'ready', refreshing: true },
    }
    for (const view of Object.keys(viewEmpty)) {
      for (const [state, source] of Object.entries(unsettled)) {
        it(`[UI-16] ${view}: nothing to show while a/x is ${state} gives the pending text, not the empty view`, async () => {
          localStorage.setItem('lighthouse.priorities', JSON.stringify({ view }))
          stub(() => json({ repos: [], runs: [], sources: [source] }))
          renderTab()
          expect(await within(await screen.findByRole('region', { name: 'Priorities' })).findByText('Nothing yet in the repos read so far.')).toBeTruthy()
          expect(screen.getByText('A repo that is still loading or failed to refresh is named above.')).toBeTruthy()
          expect(viewEmpty[view]()).toBe(false)
        })
      }

      it(`[UI-16] ${view}: every repo ready and nothing to show keeps the empty text of the view`, async () => {
        localStorage.setItem('lighthouse.priorities', JSON.stringify({ view }))
        stub(() => json({ repos: [{ slug: 'a/x', issues: [], milestones: [] }], runs: [], sources: [ready('a/x')] }))
        renderTab()
        await screen.findByTestId(`view-${view}`)
        expect(viewEmpty[view]()).toBe(true)
        expect(screen.queryByText('Nothing yet in the repos read so far.')).toBeNull()
      })
    }

    it('a repo with data shows its view while another repo still loads', async () => {
      stub(() => json({ ...PRIORITIES, repos: [PRIORITIES.repos[0]], sources: [ready('a/x'), { slug: 'a/y', state: 'loading', refreshing: false }] }))
      renderTab()
      expect(await screen.findByTestId('view-deps')).toBeTruthy()
      expect(screen.queryByText('Nothing yet in the repos read so far.')).toBeNull()
    })

    it('a blocker in a repo switched off becomes the grey card without a title', async () => {
      const blocked = {
        repos: [
          { slug: 'a/x', issues: [{ number: 1, title: 't1', url: 'u1', status: 'To do', labels: [], open_question: false, open_pr: false, blocked_by: [{ repo: 'a/y', issue: 4 }] }], milestones: [] },
          { slug: 'a/y', issues: [{ number: 4, title: 'Hidden title', url: 'u4', status: 'To do', labels: [], open_question: false, open_pr: false, blocked_by: null }], milestones: [] },
        ],
        runs: [],
      }
      stub(() => json(blocked))
      renderTab()
      expect((await screen.findByTestId('node-a/y#4')).textContent).toContain('Hidden title')
      fireEvent.click(screen.getByRole('button', { name: 'a/y' }))
      await waitFor(() => expect(screen.getByTestId('node-a/y#4').textContent).not.toContain('Hidden title'))
      expect(screen.getByTestId('node-a/y#4').textContent).toContain('a/y 4')
    })
  })

  describe('legend and colours', () => {
    // blocked_external keeps an issue without a relation on the Dependencies tab, in its block.
    const iss = (n: number, ms: { number: number; title: string } | null) => ({
      number: n, title: `t${n}`, url: `u${n}`, status: 'To do', labels: ['blocked_external'], open_question: false, open_pr: false, blocked_by: null,
      ...(ms ? { milestone: { ...ms, state: 'open', url: `https://forge/m${ms.number}` } } : {}),
    })
    const ms = (number: number, title: string) => ({ number, title, description: '', done: 0, open: 1, url: `https://forge/m${number}`, closed: [] })
    const TWO = {
      repos: [
        { slug: 'a/x', issues: [iss(1, { number: 1, title: 'Alpha' })], milestones: [ms(1, 'Alpha'), ms(2, 'Empty')] },
        { slug: 'a/y', issues: [iss(1, { number: 5, title: 'Beta' })], milestones: [ms(5, 'Beta')] },
      ],
      runs: [],
    }
    const legend = () => screen.getByRole('list', { name: 'Legend' })
    const strip = (key: string) => (within(screen.getByTestId(key)).getByTestId('card-strip') as HTMLElement).style.background
    // Blocked external starts folded: its cards render once it is open.
    const openExt = () => fireEvent.click(screen.getByRole('button', { name: /^Blocked external/ }))

    it('colours each card by family of its repo place and tint of its milestone number', async () => {
      stub(() => json(TWO))
      renderTab()
      await screen.findByRole('button', { name: 'a/x' })
      openExt()
      // a/x is repo place 0, milestone 1: family 1, tint 1 % 3 + 1 = 2.
      expect(strip('blocked-external-a/x#1')).toBe('var(--ms-1-2)')
      // a/y is repo place 1, milestone 5: family 2, tint 5 % 3 + 1 = 3.
      expect(strip('blocked-external-a/y#1')).toBe('var(--ms-2-3)')
    })

    it('a milestone option keeps its colour while filtering', async () => {
      stub(() => json(TWO))
      renderTab()
      await screen.findByRole('button', { name: 'a/x' })
      openExt()
      const swatch = () => {
        const chip = within(screen.getByRole('group', { name: 'Milestone filter' })).getByRole('button', { name: 'a/y · Beta' })
        return (chip.querySelector('i') as HTMLElement).style.background
      }
      const before = swatch()
      fireEvent.click(within(screen.getByRole('group', { name: 'Milestone filter' })).getByRole('button', { name: 'a/x · Alpha' }))
      const after = swatch()
      expect(after).toBe(before)
      expect(after).toBe(strip('blocked-external-a/y#1'))
    })

    it('a milestone keeps its colour when a repo is switched off', async () => {
      stub(() => json(TWO))
      renderTab()
      await screen.findByRole('button', { name: 'a/x' })
      openExt()
      const before = strip('blocked-external-a/y#1')
      fireEvent.click(screen.getByRole('button', { name: 'a/x' }))
      expect(screen.queryByTestId('blocked-external-a/x#1')).toBeNull()
      expect(strip('blocked-external-a/y#1')).toBe(before)
      expect(before).toBe('var(--ms-2-3)')
    })

    it('a milestone keeps its colour when another milestone closes', async () => {
      const without = { ...TWO, repos: [{ ...TWO.repos[0], milestones: [ms(1, 'Alpha')] }, TWO.repos[1]] }
      stub(() => json(TWO))
      renderTab()
      await screen.findByRole('button', { name: 'a/x' })
      openExt()
      const before = strip('blocked-external-a/y#1')
      cleanup()
      localStorage.clear()
      stub(() => json(without))
      renderTab()
      await screen.findByRole('button', { name: 'a/x' })
      openExt()
      expect(strip('blocked-external-a/y#1')).toBe(before)
      expect(strip('blocked-external-a/x#1')).toBe('var(--ms-1-2)')
    })

    it('milestones of two repos are told apart by family', async () => {
      stub(() => json(TWO))
      renderTab()
      await screen.findByRole('button', { name: 'a/x' })
      const group = within(screen.getByRole('group', { name: 'Milestone filter' }))
      const family = (name: string) =>
        (group.getByRole('button', { name }).querySelector('i') as HTMLElement).style.background.match(/--ms-(\d)-/)?.[1]
      expect(family('a/x · Alpha')).toBe('1')
      expect(family('a/y · Beta')).toBe('2')
    })

    it('a milestone has the same colour on Dependencies, Milestones and Status; the backlog stays neutral', async () => {
      stub(() => json({ ...TWO, repos: [{ ...TWO.repos[0], issues: [...TWO.repos[0].issues, iss(9, null)] }, TWO.repos[1]] }))
      renderTab()
      await screen.findByRole('button', { name: 'a/x' })
      // The same milestone (a/y 5) on each view: a card strip, a row swatch, a status stripe.
      openExt()
      expect(strip('blocked-external-a/y#1')).toBe('var(--ms-2-3)')
      fireEvent.click(screen.getByRole('button', { name: /^Milestones/ }))
      expect((within(screen.getByTestId('ms-a/y#m5')).getByTestId('swatch') as HTMLElement).style.background).toBe('var(--ms-2-3)')
      expect((screen.getByTestId('backlog').querySelector('i') as HTMLElement).style.background).toBe('var(--neutral-mark)')
      fireEvent.click(screen.getByRole('button', { name: /^Status/ }))
      const stripe = within(screen.getByTestId('view-status')).getAllByTestId('status-stripe').map((e) => (e as HTMLElement).style.background)
      expect(stripe).toContain('var(--ms-2-3)')
    })

    it('shows no milestone legend on any view: the rows, the tooltip and the filter chips name them', async () => {
      stub(() => json(TWO))
      renderTab()
      await screen.findByRole('button', { name: 'a/x' })
      for (const name of [/^Dependencies/, /^Milestones/, /^Status/]) {
        fireEvent.click(screen.getByRole('button', { name }))
        expect(screen.queryByRole('list', { name: 'Milestones' })).toBeNull()
        expect(screen.queryByText('Without milestone', { selector: 'li *' })).toBeNull()
      }
    })

    it('names the milestone of a dependency card in a tooltip on hover and on focus', async () => {
      stub(() => json(PRIORITIES))
      renderTab()
      const card = await screen.findByTestId('node-a/x#2')
      expect(screen.queryByRole('tooltip')).toBeNull()
      fireEvent.mouseEnter(card)
      const tip = screen.getByRole('tooltip')
      expect(tip.textContent).toContain('a/x 2 · t2')
      expect(tip.textContent).toContain('a/x · Alpha')
      expect(tip.textContent).toContain('to do')
      expect(card.getAttribute('aria-describedby')).toBe(tip.id)
      fireEvent.mouseLeave(card)
      expect(screen.queryByRole('tooltip')).toBeNull()
      fireEvent.focus(card)
      expect(screen.getByRole('tooltip').textContent).toContain('Alpha')
      fireEvent.blur(card)
      expect(screen.queryByRole('tooltip')).toBeNull()
      fireEvent.mouseEnter(card)
      fireEvent.keyDown(document, { key: 'Escape' })
      expect(screen.queryByRole('tooltip')).toBeNull()
    })

    it('names the milestone of a Blocked external card too, the only cards when no relation is in view', async () => {
      stub(() => json(TWO))
      renderTab()
      fireEvent.click(await screen.findByRole('button', { name: /^Blocked external/ }))
      const card = screen.getByTestId('blocked-external-a/y#1')
      fireEvent.mouseEnter(card)
      expect(screen.getByRole('tooltip').textContent).toContain('a/y · Beta')
      fireEvent.mouseLeave(card)
      fireEvent.focus(card)
      expect(screen.getByRole('tooltip').textContent).toContain('a/y · Beta')
      expect(card.getAttribute('aria-describedby')).toBe(screen.getByRole('tooltip').id)
      fireEvent.scroll(window)
      expect(screen.queryByRole('tooltip')).toBeNull()
    })

    it('lists the states in the order of the status board, then the blockades', async () => {
      stub(() => json(TWO))
      renderTab()
      await screen.findByRole('button', { name: 'a/x' })
      const items = within(legend()).getAllByRole('listitem')
      expect(items.map((li) => li.textContent)).toEqual(['needs session', 'to do', 'active', 'needs action', 'done', 'blocked by issue', 'blocked external', 'dated'])
      expect(within(legend()).getAllByTestId('legend-block').map((b) => b.getAttribute('data-state'))).toEqual([
        'needs_session', 'ready', 'active', 'needs_action', 'done',
      ])
      fireEvent.click(screen.getByRole('button', { name: /^Status/ }))
      const columns = Array.from(document.querySelectorAll('[data-testid^="status-column-"]')).map((c) => c.getAttribute('data-testid'))
      expect(columns).toEqual([
        'status-column-needs_session', 'status-column-ready', 'status-column-active', 'status-column-needs_action', 'status-column-done',
      ])
    })

    it('underlines no word in the legend and shows a dot on needs action', async () => {
      stub(() => json(TWO))
      renderTab()
      await screen.findByRole('button', { name: 'a/x' })
      const legend = screen.getByRole('list', { name: 'Legend' })
      for (const el of Array.from(legend.querySelectorAll('span'))) expect(el.className).not.toContain('underline')
      const action = within(legend).getAllByTestId('legend-block').find((b) => b.getAttribute('data-state') === 'needs_action')!
      expect(within(action).getByTestId('human-dot')).toBeTruthy()
    })

    it('a shaping milestone keeps its dotted bar border', async () => {
      const shaping = {
        repos: [{ slug: 'a/x', issues: [iss(1, { number: 1, title: 'Alpha' })], milestones: [{ ...ms(1, 'Alpha'), description: 'Status: shaping' }] }],
        runs: [],
      }
      stub(() => json(shaping))
      renderTab()
      fireEvent.click(await screen.findByRole('button', { name: /^Milestones/ }))
      expect(screen.getByTestId('bar').getAttribute('data-shaping')).toBe('true')
      expect(screen.queryByTestId('legend-shaping')).toBeNull()
    })

    it('a stored hidden repo the server no longer knows hides nothing', async () => {
      localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['gone/z'] }))
      stub(() => json(TWO))
      renderTab()
      expect((await screen.findByRole('button', { name: 'a/x' })).getAttribute('aria-pressed')).toBe('true')
    })
  })

  // Click a shape of the legend: its issues stay lit, every other issue is dimmed in place.
  describe('legend highlight', () => {
    const I = (number: number, extra: Record<string, unknown> = {}) => ({
      number, title: `t${number}`, url: `u${number}`, status: 'To do', labels: [] as string[], open_question: false, open_pr: false, blocked_by: null, ...extra,
    })
    const ms = (number: number, title: string) => ({ number, title, description: '', done: 0, open: 1, url: `https://forge/m${number}`, closed: [] })
    // 1 to do, 2 to do and blocked, 3 needs action, 4 needs session and blocked, 5 active, 6 done.
    const EVERY = {
      repos: [
        {
          slug: 'a/x',
          issues: [
            I(1, { milestone: M }),
            I(2, { milestone: M, blocked_by: [{ repo: 'a/x', issue: 1 }, { repo: 'a/x', issue: 5 }] }),
            I(3, { labels: ['needs_action'] }),
            I(4, { labels: ['needs_session', 'blocked_external'] }),
            I(5, { milestone: M, status: 'In progress' }),
          ],
          milestones: [{ ...ms(1, 'Alpha'), closed: [{ number: 6, title: 't6', url: 'u6' }], done: 1 }],
        },
      ],
      runs: [],
    }
    const button = (name: string) => within(screen.getByRole('list', { name: 'Legend' })).getByRole('button', { name })
    const pressed = () =>
      within(screen.getByRole('list', { name: 'Legend' })).getAllByRole('button').filter((b) => b.getAttribute('aria-pressed') === 'true').map((b) => b.textContent)
    const show = (name: RegExp) => fireEvent.click(screen.getByRole('button', { name }))
    const dimmed = (el: Element | null) => el?.getAttribute('data-dimmed')
    // The numbers of the lit issues of a view, from the elements that carry an issue each.
    const lit = (selector: string, nr: (el: Element) => string | null) =>
      Array.from(document.querySelectorAll(selector)).filter((el) => dimmed(el) === 'false').map(nr).sort()
    const litCards = () => lit('[data-testid^="node-"], [data-testid^="blocked-external-"]', (el) => (el.getAttribute('data-testid') ?? '').split('#')[1])
    const litRows = (testId: string) => lit(`[data-testid="${testId}"]`, (el) => el.getAttribute('data-number'))
    const litBacklog = () => lit('[data-testid="backlog"] [data-testid="block"]', (el) => el.textContent)
    // Blocked external starts folded; #4 (blocked_external) is its only card.
    const openExt = () => fireEvent.click(screen.getByRole('button', { name: /^Blocked external/ }))
    const litBlocks = () => lit('[data-testid="bar"] [data-testid="block"]', (el) => (el.getAttribute('title') ?? '').split(' ')[0])

    async function open() {
      stub(() => json(EVERY))
      renderTab()
      await screen.findByTestId('view-deps')
    }

    it('lights the issues of a state in every view, and keeps the choice between views', async () => {
      await open()
      fireEvent.click(button('to do'))
      expect(litCards()).toEqual(['1', '2'])
      show(/^Milestones/)
      expect(litBlocks()).toEqual(['1', '2'])
      fireEvent.click(screen.getByRole('button', { name: 'Backlog' }))
      expect(litBacklog()).toEqual([])
      expect(within(screen.getByTestId('backlog')).getAllByTestId('block')).toHaveLength(2)
      // Status has no legend: its columns name the state, and nothing is dimmed there.
      show(/^Status/)
      expect(litRows('status-card')).toEqual(['1', '2', '3', '4', '5', '6'])
      show(/^Dependencies/)
      expect(pressed()).toEqual(['to do'])
    })

    it('has a controller item only when an issue lies with the controller, and lights those issues', async () => {
      await open()
      expect(within(screen.getByRole('list', { name: 'Legend' })).queryByRole('button', { name: 'with controller' })).toBeNull()
      cleanup()
      stub(() => json({ ...EVERY, repos: [{ ...EVERY.repos[0], issues: [...EVERY.repos[0].issues, I(7, { milestone: M, status: 'Controller' })] }] }))
      renderTab()
      await screen.findByTestId('view-deps')
      fireEvent.click(button('with controller'))
      expect(litCards()).toEqual(['7'])
    })

    it('lights blocked by issue on every state, and blocked external on its kind and on dated', async () => {
      const dated = I(8, { milestone: M, labels: ['blocked_external'], wait: { form: 'until', date: '2027-01-13' } })
      const both = I(9, { milestone: M, blocked_by: [{ repo: 'a/x', issue: 1 }], labels: ['blocked_external'] })
      stub(() => json({ ...EVERY, repos: [{ ...EVERY.repos[0], issues: [...EVERY.repos[0].issues, dated, both] }] }))
      renderTab()
      await screen.findByTestId('view-deps')
      openExt()
      fireEvent.click(button('blocked by issue'))
      expect(litCards()).toEqual(['2', '9'])
      fireEvent.click(button('blocked external'))
      expect(litCards()).toEqual(['4', '8', '9'])
      fireEvent.click(button('dated'))
      expect(litCards()).toEqual(['8'])
    })

    it('lights none of the three blockades on a needs action issue', async () => {
      const blockedAction = I(8, { labels: ['needs_action', 'blocked_external'] })
      stub(() => json({ ...EVERY, repos: [{ ...EVERY.repos[0], issues: [...EVERY.repos[0].issues, blockedAction] }] }))
      renderTab()
      await screen.findByTestId('view-deps')
      for (const name of ['blocked by issue', 'blocked external', 'dated']) {
        fireEvent.click(button(name))
        expect(litCards()).not.toContain('8')
        fireEvent.click(button(name))
      }
    })

    it('remembers the unfolded backlog and the order of the blocks for the next visit', async () => {
      await open()
      show(/^Milestones/)
      fireEvent.click(screen.getByRole('button', { name: 'Backlog', expanded: false }))
      fireEvent.click(within(screen.getByRole('group', { name: 'Blocks' })).getByRole('button', { name: 'Number' }))
      cleanup()
      renderTab()
      expect(await screen.findByRole('button', { name: 'Backlog', expanded: true })).toBeTruthy()
      expect(within(screen.getByRole('group', { name: 'Blocks' })).getByRole('button', { name: 'Number' }).getAttribute('aria-pressed')).toBe('true')
    })

    it('keeps the choice through an Escape on Status, where no legend shows it', async () => {
      await open()
      fireEvent.click(button('to do'))
      show(/^Status/)
      fireEvent.keyDown(document.body, { key: 'Escape' })
      show(/^Dependencies/)
      expect(pressed()).toEqual(['to do'])
    })

    it('filters the Status board on what a card waits on, and keeps the choice', async () => {
      await open()
      show(/^Status/)
      const chip = (name: string) => within(screen.getByRole('group', { name: 'Waits' })).getByRole('button', { name })
      const cards = () => screen.getAllByTestId('status-card').map((c) => c.getAttribute('data-number')).sort()
      fireEvent.click(chip('not waiting'))
      expect(cards()).toEqual(['2', '4'])
      fireEvent.click(chip('waits on issue'))
      expect(cards()).toEqual(['4'])
      expect(screen.getByRole('button', { name: /^Status/ }).querySelector('span')?.textContent).toBe('1')
      expect(JSON.parse(localStorage.getItem('lighthouse.priorities') ?? '{}').waits).toEqual(['external', 'dated'])
    })

    it('replaces the choice with another shape, and drops it on a second click', async () => {
      await open()
      openExt()
      expect(pressed()).toEqual([])
      fireEvent.click(button('to do'))
      fireEvent.click(button('active'))
      expect(pressed()).toEqual(['active'])
      expect(litCards()).toEqual(['5'])
      fireEvent.click(button('active'))
      expect(pressed()).toEqual([])
      // #3 (needs action, no relation) is a Ready to go card; #4 sits in the open Blocked external.
      expect(litCards()).toEqual(['1', '2', '3', '4', '5'])
    })

    it('drops the choice on Escape', async () => {
      await open()
      fireEvent.click(button('to do'))
      fireEvent.keyDown(button('to do'), { key: 'Escape' })
      expect(pressed()).toEqual([])
    })

    it('dims a line unless both its issues are lit, without thickening it', async () => {
      await open()
      const line = (from: number) => document.querySelector(`path[data-from="a/x#${from}"][data-to="a/x#2"]`)
      fireEvent.click(button('to do'))
      expect(dimmed(line(1))).toBe('false')
      expect(line(1)?.getAttribute('stroke-width')).toBe('1.6')
      expect(dimmed(line(5))).toBe('true')
    })

    it('lets a pointed-at chain go first; Escape ends the chain, the next one the choice', async () => {
      await open()
      fireEvent.click(button('active'))
      fireEvent.mouseEnter(screen.getByTestId('node-a/x#1'))
      expect(litCards()).toEqual(['1', '2'])
      fireEvent.keyDown(document.body, { key: 'Escape' })
      expect(pressed()).toEqual(['active'])
      expect(litCards()).toEqual(['5'])
      fireEvent.keyDown(document.body, { key: 'Escape' })
      expect(pressed()).toEqual([])
    })

    it('keeps the choice when Escape closes an open filter menu', async () => {
      const milestones = [1, 2, 3, 4, 5, 6].map((n) => ms(n, `M${n}`))
      stub(() => json({ repos: [{ ...EVERY.repos[0], milestones }], runs: [] }))
      renderTab()
      await screen.findByTestId('view-deps')
      fireEvent.click(button('to do'))
      show(/^Status/)
      fireEvent.click(screen.getByRole('button', { name: /^Milestone filter/ }))
      const menu = await screen.findByRole('menu')
      fireEvent.keyDown(menu, { key: 'Escape' })
      await waitFor(() => expect(screen.queryByRole('menu')).toBeNull())
      show(/^Dependencies/)
      expect(pressed()).toEqual(['to do'])
    })
  })

  describe('deps sort switch', () => {
    const I = (number: number, by: number[], prio_weight = 0) => ({
      number, title: `t${number}`, url: `u${number}`, status: 'To do', labels: [], open_question: false, open_pr: false,
      prio_weight, factor: 0, blocked_by: by.length ? by.map((issue) => ({ repo: 'a/x', issue })) : null,
    })
    // Column 0: 1, 2, 3. Weights: 3 blocks two issues (2), 1 and 2 one each. Prio-weights run the other way round.
    const SORT = {
      repos: [
        {
          slug: 'a/x',
          issues: [I(1, [], 5), I(2, [], 1), I(3, [], 2), I(4, [3]), I(5, [3]), I(6, [1]), I(7, [2])],
          milestones: [],
        },
      ],
      runs: [],
    }
    const column = () =>
      [1, 2, 3]
        .map((n) => ({ n, top: Number.parseFloat(screen.getByTestId(`node-a/x#${n}`).style.top) }))
        .sort((a, b) => a.top - b.top)
        .map((x) => x.n)
    const sortGroup = () => within(screen.getByRole('group', { name: 'Sort' }))

    it('shows Prio-weight, Weight, Fewest crossings in Dependencies with Prio-weight pressed', async () => {
      stub(() => json(SORT))
      renderTab()
      await screen.findByTestId('view-deps')
      const names = sortGroup().getAllByRole('button').map((b) => b.textContent)
      expect(names).toEqual(['Prio-weight', 'Weight', 'Fewest crossings'])
      expect(sortGroup().getByRole('button', { name: 'Prio-weight' }).getAttribute('aria-pressed')).toBe('true')
      expect(sortGroup().getByRole('button', { name: 'Weight' }).getAttribute('aria-pressed')).toBe('false')
      expect(column()).toEqual([1, 3, 2])
    })

    it('clicking Weight stores depsOrder weight and reorders the column', async () => {
      stub(() => json(SORT))
      renderTab()
      await screen.findByTestId('view-deps')
      fireEvent.click(sortGroup().getByRole('button', { name: 'Weight' }))
      expect(sortGroup().getByRole('button', { name: 'Weight' }).getAttribute('aria-pressed')).toBe('true')
      expect(JSON.parse(localStorage.getItem('lighthouse.priorities') as string).depsOrder).toBe('weight')
      expect(column()[0]).toBe(3)
      expect(column()).not.toEqual([1, 3, 2])
    })

    it('works without localStorage', async () => {
      vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
        throw new Error('denied')
      })
      vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
        throw new Error('denied')
      })
      stub(() => json(SORT))
      renderTab()
      await screen.findByTestId('view-deps')
      expect(sortGroup().getByRole('button', { name: 'Prio-weight' }).getAttribute('aria-pressed')).toBe('true')
      fireEvent.click(sortGroup().getByRole('button', { name: 'Weight' }))
      expect(column()[0]).toBe(3)
    })

    it('is absent in Milestones', async () => {
      stub(() => json(SORT))
      renderTab()
      await screen.findByTestId('view-deps')
      fireEvent.click(screen.getByRole('button', { name: /^Milestones/ }))
      expect(screen.queryByRole('group', { name: 'Sort' })).toBeNull()
    })
  })

  describe('priority switch', () => {
    // Computed order: Beta (0 open) before Alpha (2 open); the ranks put Alpha first.
    const RANKED = {
      repos: [
        {
          slug: 'a/x',
          issues: PRIORITIES.repos[0].issues,
          milestones: [
            { number: 1, title: 'Alpha', description: 'Priority: 1', done: 0, open: 2 },
            { number: 2, title: 'Beta', description: 'Priority: 2', done: 1, open: 0 },
          ],
        },
      ],
      runs: [],
    }
    const order = () => screen.getAllByTestId(/^ms-/).map((e) => e.getAttribute('data-testid'))

    it('shows the switch only in the milestones view, % done by default', async () => {
      stub(() => json(RANKED))
      renderTab()
      await screen.findByTestId('view-deps')
      expect(screen.queryByRole('button', { name: 'Priority' })).toBeNull()
      fireEvent.click(screen.getByRole('button', { name: /^Milestones/ }))
      const computed = screen.getByRole('button', { name: '% done' })
      expect(computed.textContent).toBe('%')
      expect(computed.getAttribute('aria-pressed')).toBe('true')
      expect(screen.getByRole('button', { name: 'Priority' }).getAttribute('aria-pressed')).toBe('false')
      expect(order()).toEqual(['ms-a/x#m2', 'ms-a/x#m1'])
    })

    it('Priority reorders the list and survives a remount through the prefs', async () => {
      stub(() => json(RANKED))
      renderTab()
      await screen.findByTestId('view-deps')
      fireEvent.click(screen.getByRole('button', { name: /^Milestones/ }))
      fireEvent.click(screen.getByRole('button', { name: 'Priority' }))
      expect(screen.getByRole('button', { name: 'Priority' }).getAttribute('aria-pressed')).toBe('true')
      expect(order()).toEqual(['ms-a/x#m1', 'ms-a/x#m2'])
      expect(JSON.parse(localStorage.getItem('lighthouse.priorities') as string).msOrder).toBe('priority')
      cleanup()
      renderTab()
      expect((await screen.findByRole('button', { name: 'Priority' })).getAttribute('aria-pressed')).toBe('true')
      expect(order()).toEqual(['ms-a/x#m1', 'ms-a/x#m2'])
    })

    it('a click posts the planned swap, and a 409 shows the conflict text', async () => {
      localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'milestones', msOrder: 'priority' }))
      const posts: Array<{ body: unknown; resolve: (r: Response) => void }> = []
      vi.stubGlobal(
        'fetch',
        vi.fn().mockImplementation((url: string, init?: RequestInit) => {
          if (url === '/api/priorities') return json(answer(RANKED, url))
          if (url === '/api/priorities/milestone-ranks' && init?.method === 'POST') {
            return new Promise<Response>((resolve) => posts.push({ body: JSON.parse(init.body as string), resolve }))
          }
          return new Promise<Response>(() => {})
        }),
      )
      const client = renderTab()
      const beta = await screen.findByTestId('ms-a/x#m2')
      fireEvent.click(within(beta).getByRole('button', { name: /up/i }))
      await waitFor(() => expect(posts).toHaveLength(1))
      expect(posts[0].body).toEqual({
        repo: 'a/x',
        changes: [
          { number: 2, from: 2, to: 1 },
          { number: 1, from: 1, to: 2 },
        ],
      })
      // Optimistic: Beta is on top while the request runs, and its buttons are off.
      expect(order()).toEqual(['ms-a/x#m2', 'ms-a/x#m1'])
      expect((within(screen.getByTestId('ms-a/x#m2')).getByRole('button', { name: /down/i }) as HTMLButtonElement).disabled).toBe(true)
      posts[0].resolve(await json({ detail: 'rank changed' }, 409))
      const alert = await screen.findByRole('alert')
      expect(alert.textContent).toBe('The order was just changed elsewhere; the list has been refreshed.')
      await waitFor(() => expect(order()).toEqual(['ms-a/x#m1', 'ms-a/x#m2']))
      client.clear()
    })
  })

  describe('PrioritiesTab status tab', () => {
    const B = { number: 2, state: 'open', title: 'Beta', url: 'u-m2' }
    const mk = (n: number, milestone?: typeof M) => ({
      number: n, title: `t${n}`, url: `u${n}`, status: 'To do', labels: [], open_question: false, open_pr: false, blocked_by: null, ...(milestone ? { milestone } : {}),
    })
    const DATA = {
      repos: [
        { slug: 'a/x', issues: [mk(1, M), mk(2, M), mk(3)], milestones: [{ number: 1, title: 'Alpha', url: 'u-m1', description: '', done: 0, open: 2 }] },
        { slug: 'a/y', issues: [mk(4, B)], milestones: [{ number: 2, title: 'Beta', url: 'u-m2', description: '', done: 0, open: 1 }] },
      ],
      runs: [],
    }
    const tab = () => screen.getByRole('button', { name: /^Status/ })
    const tabCount = () => tab().querySelector('span')?.textContent
    const chips = () => within(screen.getByRole('group', { name: 'Milestone filter' }))
    const cards = () => screen.queryAllByTestId('status-card').map((c) => c.getAttribute('data-number'))
    const stored = () => JSON.parse(localStorage.getItem('lighthouse.priorities') ?? '{}')

    async function open() {
      const fetch = stub(() => json(DATA))
      renderTab()
      await screen.findByTestId('view-deps')
      fireEvent.click(tab())
      await screen.findByTestId('view-status')
      return fetch
    }

    it('the Status tab opens the kanban and counts open issues in view', async () => {
      await open()
      expect(tabCount()).toBe('4')
      expect(cards()).toHaveLength(4)
    })

    it('has a chip per open milestone plus Without milestone, all on', async () => {
      await open()
      for (const name of ['a/x · Alpha', 'a/y · Beta', 'Without milestone']) {
        expect(chips().getByRole('button', { name }).getAttribute('aria-pressed')).toBe('true')
      }
    })

    it('a chip off hides its cards, updates the number and stores the hidden milestones', async () => {
      await open()
      fireEvent.click(chips().getByRole('button', { name: 'a/x · Alpha' }))
      expect(cards()).toEqual(['3', '4'])
      expect(tabCount()).toBe('2')
      expect(stored().hiddenMilestones).toEqual(['a/x#m1'])
    })

    it('a repo chip off hides that repo cards and updates the number', async () => {
      await open()
      fireEvent.click(screen.getByRole('button', { name: 'a/y' }))
      expect(cards()).not.toContain('4')
      expect(tabCount()).toBe('3')
    })

    it('restores a stored key of an existing milestone', async () => {
      localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'status', hiddenMilestones: ['a/x#m1', 'backlog'] }))
      stub(() => json(DATA))
      renderTab()
      await screen.findByTestId('view-status')
      expect(cards()).toEqual(['4'])
      expect(chips().getByRole('button', { name: 'a/y · Beta' }).getAttribute('aria-pressed')).toBe('true')
      expect(chips().getByRole('button', { name: 'a/x · Alpha' }).getAttribute('aria-pressed')).toBe('false')
    })

    it('ignores a stored key of a milestone that no longer exists', async () => {
      localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'status', hiddenMilestones: ['a/x#m99'] }))
      stub(() => json(DATA))
      renderTab()
      await screen.findByTestId('view-status')
      expect(cards()).toHaveLength(4)
    })

    it('a hidden repo keeps its milestone choice: only keys of the repo in the answer change', async () => {
      const fetch = await open()
      fireEvent.click(screen.getByRole('button', { name: 'a/y' }))
      // The answer without a/y is in: the chip of a/x has lost its repo prefix.
      fireEvent.click(await chips().findByRole('button', { name: 'Alpha' }))
      expect(fetch.mock.calls.map((c) => c[0])).toContain('/api/priorities?hidden=a%2Fy')
      expect(stored().hiddenMilestones).toEqual(['a/x#m1'])
      fireEvent.click(screen.getByRole('button', { name: 'a/y' }))
      expect((await chips().findByRole('button', { name: 'a/y · Beta' })).getAttribute('aria-pressed')).toBe('true')
      expect(cards()).toEqual(['3', '4'])
    })

    it('keeps a stored key of a repo outside the answer when a milestone in view is switched', async () => {
      localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'status', hiddenMilestones: ['a/y#m2'] }))
      localStorage.setItem('lighthouse.repos', JSON.stringify({ hidden: ['a/y'] }))
      stub(() => json(DATA))
      renderTab()
      await screen.findByTestId('view-status')
      fireEvent.click(chips().getByRole('button', { name: 'Alpha' }))
      expect(stored().hiddenMilestones).toEqual(['a/y#m2', 'a/x#m1'])
      fireEvent.click(screen.getByRole('button', { name: 'a/y' }))
      expect((await chips().findByRole('button', { name: 'a/y · Beta' })).getAttribute('aria-pressed')).toBe('false')
    })

    it('a milestone that appears later starts on', async () => {
      localStorage.setItem('lighthouse.priorities', JSON.stringify({ view: 'status', hiddenMilestones: ['a/x#m1'] }))
      let body: unknown = DATA
      stub(() => json(body))
      const client = renderTab()
      await screen.findByTestId('view-status')
      const gamma = { number: 3, title: 'Gamma', url: 'u-m3', description: '', done: 0, open: 1 }
      body = { ...DATA, repos: [{ ...DATA.repos[0], milestones: [...DATA.repos[0].milestones, gamma] }, DATA.repos[1]] }
      await act(() => client.refetchQueries())
      expect((await chips().findByRole('button', { name: 'a/x · Gamma' })).getAttribute('aria-pressed')).toBe('true')
      expect(chips().getByRole('button', { name: 'a/x · Alpha' }).getAttribute('aria-pressed')).toBe('false')
    })

    it('stores an empty list again when every milestone is switched back on', async () => {
      await open()
      fireEvent.click(chips().getByRole('button', { name: 'a/x · Alpha' }))
      expect(stored().hiddenMilestones).toEqual(['a/x#m1'])
      fireEvent.click(chips().getByRole('button', { name: 'a/x · Alpha' }))
      expect(stored().hiddenMilestones).toEqual([])
    })

    // Six milestones plus Without milestone: past the UI-31 limit, so the filter is a dropdown.
    const MANY = {
      repos: [
        {
          slug: 'a/x',
          issues: [mk(1, M), mk(2, B), mk(3)],
          milestones: [1, 2, 3, 4, 5, 6].map((n) => ({ number: n, title: `M${n}`, url: `u-m${n}`, description: '', done: 0, open: 1 })),
        },
      ],
      runs: [],
    }

    async function openMenu() {
      stub(() => json(MANY))
      renderTab()
      await screen.findByTestId('view-deps')
      fireEvent.click(tab())
      await screen.findByTestId('view-status')
      fireEvent.click(screen.getByRole('button', { name: 'Milestone filter All (7)' }))
      return screen.findByRole('menu')
    }

    it('Select none in the milestone dropdown hides every card and stores every milestone as hidden', async () => {
      const menu = await openMenu()
      fireEvent.click(within(menu).getByRole('menuitem', { name: 'Select none' }))
      expect(cards()).toEqual([])
      expect(tabCount()).toBe('0')
      expect(stored().hiddenMilestones).toEqual(['a/x#m1', 'a/x#m2', 'a/x#m3', 'a/x#m4', 'a/x#m5', 'a/x#m6', 'backlog'])
      expect(screen.getByRole('button', { name: 'Milestone filter None' })).toBeTruthy()
    })

    it('Select all after Select none shows every card again and stores nothing hidden', async () => {
      const menu = await openMenu()
      fireEvent.click(within(menu).getByRole('menuitem', { name: 'Select none' }))
      fireEvent.click(within(menu).getByRole('menuitem', { name: 'Select all' }))
      expect(cards()).toEqual(['1', '2', '3'])
      expect(stored().hiddenMilestones).toEqual([])
    })

    it('Select none in the dropdown leaves the choices of a hidden repo alone', async () => {
      const data = { ...MANY, repos: [...MANY.repos, { slug: 'a/y', issues: [mk(4, B)], milestones: [{ number: 2, title: 'Beta', url: 'u-m2', description: '', done: 0, open: 1 }] }] }
      stub(() => json(data))
      renderTab()
      await screen.findByTestId('view-deps')
      fireEvent.click(tab())
      await screen.findByTestId('view-status')
      fireEvent.click(screen.getByRole('button', { name: 'a/y' }))
      // The answer without a/y is in once its milestone has left the menu.
      fireEvent.click(await screen.findByRole('button', { name: 'Milestone filter All (7)' }))
      fireEvent.click(within(await screen.findByRole('menu')).getByRole('menuitem', { name: 'Select none' }))
      expect(stored().hiddenMilestones).toEqual(['a/x#m1', 'a/x#m2', 'a/x#m3', 'a/x#m4', 'a/x#m5', 'a/x#m6', 'backlog'])
      fireEvent.click(screen.getByRole('button', { name: 'a/y' }))
      await waitFor(() => expect(cards()).toEqual(['4']))
    })

    it('a checkbox in the milestone dropdown hides only that milestone', async () => {
      const menu = await openMenu()
      fireEvent.click(within(menu).getByRole('menuitemcheckbox', { name: 'M2' }))
      expect(cards()).toEqual(['1', '3'])
      expect(stored().hiddenMilestones).toEqual(['a/x#m2'])
    })

    it('shows the milestone filter on Status and Dependencies, not on Milestones', async () => {
      await open()
      fireEvent.click(screen.getByRole('button', { name: /^Dependencies/ }))
      expect(screen.getByRole('group', { name: 'Milestone filter' })).toBeTruthy()
      fireEvent.click(screen.getByRole('button', { name: /^Milestones/ }))
      expect(screen.queryByRole('group', { name: 'Milestone filter' })).toBeNull()
    })

    it('a milestone filter choice on Dependencies holds on Status and the other way round, and survives a remount', async () => {
      await open()
      fireEvent.click(screen.getByRole('button', { name: /^Dependencies/ }))
      fireEvent.click(chips().getByRole('button', { name: 'a/x · Alpha' }))
      expect(stored().hiddenMilestones).toEqual(['a/x#m1'])
      fireEvent.click(tab())
      expect(cards()).toEqual(['3', '4'])
      fireEvent.click(chips().getByRole('button', { name: 'a/y · Beta' }))
      fireEvent.click(screen.getByRole('button', { name: /^Dependencies/ }))
      expect(chips().getByRole('button', { name: 'a/x · Alpha' }).getAttribute('aria-pressed')).toBe('false')
      expect(chips().getByRole('button', { name: 'a/y · Beta' }).getAttribute('aria-pressed')).toBe('false')
      cleanup()
      stub(() => json(DATA))
      renderTab()
      await screen.findByTestId('view-deps')
      expect(chips().getByRole('button', { name: 'a/x · Alpha' }).getAttribute('aria-pressed')).toBe('false')
      expect(chips().getByRole('button', { name: 'Without milestone' }).getAttribute('aria-pressed')).toBe('true')
    })

    it('the milestone filter narrows the tab count, also for Without milestone', async () => {
      await open()
      fireEvent.click(screen.getByRole('button', { name: /^Dependencies/ }))
      const depsCount = () => screen.getByRole('button', { name: /^Dependencies/ }).querySelector('span')?.textContent
      expect(depsCount()).toBe('4')
      fireEvent.click(chips().getByRole('button', { name: 'a/x · Alpha' }))
      expect(depsCount()).toBe('2')
      fireEvent.click(chips().getByRole('button', { name: 'Without milestone' }))
      expect(depsCount()).toBe('1')
    })
  })
})

describe('PrioritiesTab search', () => {
  const field = () => screen.getByRole('searchbox', { name: 'Search' }) as HTMLInputElement
  const legendButton = (name: string) => within(screen.getByRole('list', { name: 'Legend' })).getByRole('button', { name })
  const type = (value: string) => fireEvent.change(field(), { target: { value } })

  async function open(url = '/') {
    history.replaceState(null, '', url)
    stub(() => json(PRIORITIES))
    renderTab()
    await screen.findByTestId('view-deps')
  }

  it('starts from pq in the address, keeps it out of localStorage and writes a new term back', async () => {
    await open('/?pq=t3&x=1#priorities')
    expect(field().value).toBe('t3')
    type('t2')
    expect(window.location.search).toBe('?pq=t2&x=1')
    expect(window.location.hash).toBe('#priorities')
    fireEvent.click(screen.getByRole('button', { name: /^Milestones/ }))
    const stored = Object.keys(localStorage).map((k) => localStorage.getItem(k) ?? '')
    expect(stored.some((v) => v.includes('t2') || v.includes('pq'))).toBe(false)
  })

  it('keeps the term through a remount from the address', async () => {
    await open()
    type('t1')
    cleanup()
    stub(() => json(PRIORITIES))
    renderTab()
    await screen.findByTestId('view-deps')
    expect(field().value).toBe('t1')
  })

  it('clears the term on the first Escape and the legend choice on the second, both in the field', async () => {
    await open()
    fireEvent.click(legendButton('to do'))
    type('t1')
    expect(fireEvent.keyDown(field(), { key: 'Escape' })).toBe(false)
    expect(field().value).toBe('')
    expect(legendButton('to do').getAttribute('aria-pressed')).toBe('true')
    expect(window.location.search).toBe('')
    // The field is empty now: it leaves Escape unhandled, so the legend listener takes it.
    expect(fireEvent.keyDown(field(), { key: 'Escape' })).toBe(true)
    expect(legendButton('to do').getAttribute('aria-pressed')).toBe('false')
  })

  it('lets the first Escape in a whitespace-only field clear the legend choice', async () => {
    await open()
    fireEvent.click(legendButton('to do'))
    type('  ')
    expect(fireEvent.keyDown(field(), { key: 'Escape' })).toBe(true)
    expect(legendButton('to do').getAttribute('aria-pressed')).toBe('false')
  })

  it('clears the term on Escape on Status too, where no legend shows', async () => {
    await open()
    fireEvent.click(screen.getByRole('button', { name: /^Status/ }))
    type('t1')
    fireEvent.keyDown(field(), { key: 'Escape' })
    expect(field().value).toBe('')
  })
})

describe('PrioritiesTab search in the views', () => {
  const field = () => screen.getByRole('searchbox', { name: 'Search' })
  const type = (value: string) => fireEvent.change(field(), { target: { value } })
  const show = (name: RegExp) => fireEvent.click(screen.getByRole('button', { name }))
  const badge = (name: RegExp) => screen.getByRole('button', { name }).querySelector('span')?.textContent
  // PRIORITIES with the closed #6 in Alpha and #3 blocked external.
  const BODY = {
    ...WITH_EXT,
    repos: [{ ...WITH_EXT.repos[0], milestones: [{ ...PRIORITIES.repos[0].milestones[0], done: 1, closed: [{ number: 6, title: 't6', url: 'u6' }] }] }, WITH_EXT.repos[1]],
  }

  async function open() {
    stub(() => json(BODY))
    renderTab()
    await screen.findByTestId('view-deps')
  }

  it('[UI-27] says per view how many of the issues in view the term finds, and leaves the view counts alone', async () => {
    await open()
    expect(screen.getByRole('status').textContent).toBe('')
    // "alpha" is the milestone of #1, #2 and the closed #6.
    type('alpha')
    expect(screen.getByRole('status').textContent).toBe('2 of 3 found')
    show(/^Milestones/)
    // Milestones counts its closed blocks: #1, #2, #6 in the bar and #3 in the backlog.
    expect(screen.getByRole('status').textContent).toBe('3 of 4 found')
    show(/^Status/)
    // Status counts its open cards only.
    expect(screen.getByRole('status').textContent).toBe('2 of 3 found')
    expect([badge(/^Dependencies/), badge(/^Milestones/), badge(/^Status/)]).toEqual(['3', '1', '3'])
  })

  it('opens the folded backlog while the term finds an issue in it, without storing it', async () => {
    await open()
    show(/^Milestones/)
    const backlog = () => within(screen.getByTestId('backlog')).getByRole('button', { name: 'Backlog' }) as HTMLButtonElement
    expect(backlog().getAttribute('aria-expanded')).toBe('false')
    const before = localStorage.getItem('lighthouse.priorities')
    type('t3')
    expect(backlog().getAttribute('aria-expanded')).toBe('true')
    expect(backlog().disabled).toBe(true)
    expect(localStorage.getItem('lighthouse.priorities')).toBe(before)
    // A term that finds nothing in the backlog leaves it as it was.
    type('t1')
    expect(screen.queryByTestId('backlog')).toBeNull()
    type('')
    expect(backlog().getAttribute('aria-expanded')).toBe('false')
    expect(backlog().disabled).toBe(false)
  })

  it('opens Blocked external while the term finds an issue in it, and gives back its own fold', async () => {
    await open()
    const ext = () => screen.getByRole('button', { name: /^Blocked external/ }) as HTMLButtonElement
    expect(ext().getAttribute('aria-expanded')).toBe('false')
    type('t1')
    expect(ext().getAttribute('aria-expanded')).toBe('false')
    type('t3')
    expect(ext().getAttribute('aria-expanded')).toBe('true')
    expect(ext().disabled).toBe(true)
    type('')
    expect(ext().getAttribute('aria-expanded')).toBe('false')
    expect(ext().disabled).toBe(false)
  })

  it('lights what the term finds on Dependencies and keeps the term on another view', async () => {
    await open()
    type('t2')
    const dimmed = (n: number) => screen.getByTestId(`node-a/x#${n}`).getAttribute('data-dimmed')
    expect([dimmed(1), dimmed(2)]).toEqual(['true', 'false'])
    show(/^Status/)
    expect(screen.getAllByTestId('status-card').map((c) => c.getAttribute('data-number'))).toEqual(['2'])
  })

  it('[UI-16] replaces the view by the search empty state when the term finds nothing in view', async () => {
    await open()
    for (const view of [/^Dependencies/, /^Milestones/, /^Status/]) {
      show(view)
      type('zzz')
      expect(screen.getByText(/Nothing found for "zzz" in a\/x, a\/y/)).toBeTruthy()
      expect(screen.queryByTestId(/^view-/)).toBeNull()
      type('')
      expect(screen.getByTestId(/^view-/)).toBeTruthy()
    }
  })

  it('keeps Milestones and Status in view when only a closed issue matches, Dependencies does not', async () => {
    await open()
    type('t6')
    expect(screen.getByText(/Nothing found for "t6"/)).toBeTruthy()
    show(/^Milestones/)
    expect(screen.getByTestId('view-milestones')).toBeTruthy()
    expect(screen.queryByText(/Nothing found/)).toBeNull()
    show(/^Status/)
    expect(screen.getByTestId('view-status')).toBeTruthy()
    expect(screen.queryByText(/Nothing found/)).toBeNull()
  })

  it('shows the search empty state, not "No open milestones.", on Milestones without milestones', async () => {
    stub(() => json({ repos: [{ slug: 'a/x', issues: [PRIORITIES.repos[0].issues[2]], milestones: [] }], runs: [] }))
    renderTab()
    await screen.findByTestId('view-deps')
    show(/^Milestones/)
    type('zzz')
    expect(screen.getByText(/Nothing found for "zzz"/)).toBeTruthy()
    expect(screen.queryByText(/No open milestones/)).toBeNull()
    // A hit in the backlog keeps the view: there is something to show.
    type('t3')
    expect(screen.getByTestId('view-milestones')).toBeTruthy()
    expect(screen.queryByText(/Nothing found/)).toBeNull()
  })
})
