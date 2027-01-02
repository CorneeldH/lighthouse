import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { newQueryClient } from '@/lib/queries'
import type { Highlight } from '@/lib/priorities/highlight'
import type { Issue, Milestone, Repo, Run } from '@/api/lighthouse'
import { buildGraph, type MilestoneRow } from '@/lib/priorities/derive'
import { assignColors } from '@/lib/priorities/palette'
import { parseQuery } from '@/lib/searchMatch'
import { MilestonesView } from './MilestonesView'
import type { ViewProps } from './types'

// jsdom has no layout: the bar reports `barWidth`, and the ResizeObserver fires once on observe.
let barWidth = 1000
beforeEach(() => {
  barWidth = 1000
  vi.stubGlobal(
    'ResizeObserver',
    class {
      cb: () => void
      constructor(cb: () => void) {
        this.cb = cb
      }
      observe() {
        this.cb()
      }
      disconnect() {}
    },
  )
  // The client double of the suggestions panel: the backlog has no judgment, and no request reaches a server.
  vi.stubGlobal(
    'fetch',
    vi.fn(() => Promise.resolve(new Response(JSON.stringify({ repo: '', generated_at: '', running: false, last_error: '', suggestions: {} }), { status: 200 }))),
  )
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    const w = this.getAttribute('data-testid') === 'bar' ? barWidth : 0
    return { width: w, height: 18, top: 0, left: 0, right: w, bottom: 18, x: 0, y: 0, toJSON: () => ({}) }
  })
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const A = 'a/x'
const iss = (
  number: number,
  ms: number | null,
  by: Array<[string, number]> = [],
  extra: Partial<Issue> = {},
): Issue => ({
  number,
  title: `title-${number}`,
  url: `https://forge/${number}`,
  status: 'To do',
  label_names: [],
  labels: [],
  open_question: false,
  open_pr: false,
  question_need: '',
  prio_weight: 0,
  factor: 0,
  blocked_by: by.length ? by.map(([r, i]) => ({ repo: r, issue: i })) : null,
  ...(ms === null ? {} : { milestone: { number: ms, state: 'open', title: `M${ms}`, url: `u-m${ms}` } }),
  ...extra,
})
const ms = (number: number, done: number, open: number, description = ''): Milestone => ({
  number,
  title: `M${number}`,
  done,
  open,
  description,
  url: `u-m${number}`,
  closed: [],
})
const repo = (slug: string, issues: Issue[], milestones: Milestone[]): Repo => ({ search_url: '', slug, issues, milestones })

function view(repos: Repo[], selected: string[] = [A], runs: Run[] = [], highlight: Highlight | null = null, extra: Partial<ViewProps> = {}) {
  const graph = buildGraph(repos, runs)
  const colors = assignColors(
    repos
      .filter((r) => selected.includes(r.slug))
      .flatMap((r) => (r.milestones ?? []).map((m) => ({ repo: r.slug, number: m.number }))),
    repos.map((r) => r.slug),
  )
  return render(
    <QueryClientProvider client={newQueryClient()}>
      <MilestonesView graph={graph} repos={repos} selected={new Set(selected)} colors={colors} highlight={highlight} {...extra} />
    </QueryClientProvider>,
  )
}
const row = (key: string) => screen.getByTestId(`ms-${key}`)
const blocks = (key: string) => within(row(key)).getAllByTestId('block')

describe('MilestonesView', () => {
  it('counts done, active and not yet, and names outside blockers only when there are some', () => {
    const r = repo(
      A,
      [iss(1, 1, [], { status: 'In progress' }), iss(2, 1), iss(3, null), iss(4, 2, [[A, 3]])],
      [ms(1, 2, 2), ms(2, 0, 1)],
    )
    view([r])
    expect(within(row(`${A}#m1`)).getByText('2 done · 1 active · 1 not yet')).toBeTruthy()
    expect(within(row(`${A}#m2`)).getByText('0 done · 0 active · 1 not yet · 1 outside blocker')).toBeTruthy()
  })

  it('pluralises outside blockers', () => {
    const r = repo(A, [iss(1, null), iss(2, null), iss(3, 1, [[A, 1], [A, 2]])], [ms(1, 0, 1)])
    view([r])
    expect(within(row(`${A}#m1`)).getByText(/· 2 outside blockers$/)).toBeTruthy()
  })

  it('draws one block per issue grouped by state: done, needs action, active, ready, needs session', () => {
    const r = repo(
      A,
      [
        iss(1, 1, [[A, 2]]),
        iss(2, 1, [], { labels: ['needs_session'] }),
        iss(3, 1),
        iss(4, 1, [], { status: 'In progress', labels: ['needs_action'] }),
        iss(5, 1, [], { status: 'In progress' }),
      ],
      [{ ...ms(1, 1, 5), closed: [{ number: 9, title: 'c9', url: 'u9' }] }],
    )
    view([r])
    expect(
      blocks(`${A}#m1`).map((b) => [b.getAttribute('data-state'), b.title]),
    ).toEqual([
      ['done', '9 c9 · done'],
      ['needs_action', '4 title-4 · needs action'],
      ['active', '5 title-5 · active'],
      ['ready', '3 title-3 · to do'],
      ['ready', '1 title-1 · to do · waits on 2'],
      ['needs_session', '2 title-2 · needs session'],
    ])
  })

  it('draws needs_session and needs_action blocks as white shapes with a thin line, needs_action with its number in a pill', () => {
    view([
      repo(A, [iss(1, 1, [], { labels: ['needs_session'] }), iss(2, 1, [], { status: 'In progress', labels: ['needs_action'] })], [ms(1, 0, 2)]),
    ])
    const [hands, mind] = blocks(`${A}#m1`)
    expect(hands.getAttribute('data-state')).toBe('needs_action')
    expect(hands.className).not.toContain('stripe')
    expect(hands.className.split(' ')).toContain('bg-human-surface')
    expect(hands.style.boxShadow).toBe('inset 0 0 0 1px var(--outline)')
    expect(hands.querySelector('[data-testid="human-dot"]')).toBeNull()
    expect(within(hands).getByText('2').className.split(' ')).toContain('human-pill')
    expect(mind.getAttribute('data-state')).toBe('needs_session')
    expect(mind.className.split(' ')).toContain('bg-human-surface')
    expect(mind.style.boxShadow).toBe('inset 0 0 0 1px var(--outline)')
    expect(blocks(`${A}#m1`).every((x) => !x.hasAttribute('data-needs-human'))).toBe(true)
  })

  it('links the row title to the milestone url, and shows plain text when the url is empty', () => {
    view([repo(A, [], [ms(1, 0, 0), { ...ms(2, 0, 0), url: '' }])])
    const link = within(row(`${A}#m1`)).getByRole('link', { name: 'M1' })
    expect(link.getAttribute('href')).toBe('u-m1')
    expect(link.getAttribute('target')).toBe('_blank')
    expect(within(row(`${A}#m2`)).queryByRole('link', { name: 'M2' })).toBeNull()
    expect(within(row(`${A}#m2`)).getByText('M2')).toBeTruthy()
  })

  it('opens the issue url in a new tab on click', () => {
    view([repo(A, [iss(7, 1)], [ms(1, 0, 1)])])
    const b = blocks(`${A}#m1`)[0]
    expect(b.tagName).toBe('A')
    expect(b.getAttribute('href')).toBe('/api/latest-comment?repo=a%2Fx&issue=7')
    expect(b.getAttribute('target')).toBe('_blank')
  })

  it('gives a row of four digit numbers room for the widest chip before it shows them', () => {
    // minLabelWidth of four digits is 36: (74 - 2) / 2 = 36 px each, (73 - 2) / 2 = 35.5 px each.
    const r = repo(A, [iss(1151, 1), iss(1152, 1)], [ms(1, 0, 2)])
    barWidth = 74
    view([r])
    expect(blocks(`${A}#m1`).map((b) => b.textContent)).toEqual(['1151', '1152'])
    cleanup()
    barWidth = 73
    view([r])
    expect(blocks(`${A}#m1`).map((b) => b.textContent)).toEqual(['', ''])
  })

  it('makes the outside column as wide as three outside blockers with their number, the same on every row', () => {
    // Shown outside blockers 1151 and 7: minLabelWidth 36, plus 7 for padding and border, three of
    // them and two gaps: 3 * 43 + 4 = 133 px. Each outside block is at least 43 px wide.
    const r = repo(
      A,
      [iss(1151, 2), iss(2, 1, [[A, 1151]]), iss(7, null), iss(3, 2, [[A, 7]])],
      [ms(1, 0, 1), ms(2, 0, 2)],
    )
    view([r], [A], [], null, { backlogOpen: true })
    const col = (key: string) => within(row(key)).getByTestId('outside-col')
    expect(col(`${A}#m1`).style.width).toBe('133px')
    expect(col(`${A}#m2`).style.width).toBe('133px')
    expect((within(col(`${A}#m1`)).getByTestId('outside') as HTMLElement).style.minWidth).toBe('43px')
    expect(screen.getByTestId('backlog-spacer').style.width).toBe('133px')
  })

  it('keeps the outside column at three blocks of the floor width with small numbers', () => {
    // minLabelWidth 28, plus 7: 3 * 35 + 4 = 109 px.
    view([repo(A, [iss(1, 2), iss(2, 1, [[A, 1]])], [ms(1, 0, 1), ms(2, 0, 1)])])
    expect(within(row(`${A}#m1`)).getByTestId('outside-col').style.width).toBe('109px')
  })

  it('shows the number in a block from minLabelWidth on, and only the hover title below it', () => {
    // Two blocks with a 2 px gap: (58 - 2) / 2 = 28 px each, (57 - 2) / 2 = 27.5 px each.
    const r = repo(A, [iss(1, 1), iss(2, 1)], [ms(1, 0, 2)])
    barWidth = 58
    view([r])
    expect(blocks(`${A}#m1`).map((b) => b.textContent)).toEqual(['1', '2'])
    cleanup()
    barWidth = 57
    view([r])
    const narrow = blocks(`${A}#m1`)
    expect(narrow.map((b) => b.textContent)).toEqual(['', ''])
    expect(narrow[0].getAttribute('title')).toBe('1 title-1 · to do')
  })

  it('draws an outside blocker solid in the colour of its own milestone, in the fixed column', () => {
    const r = repo(
      A,
      [iss(1, 2), iss(2, 1, [[A, 1]]), iss(3, 2)],
      [ms(1, 0, 1), ms(2, 0, 2)],
    )
    view([r])
    const withOut = within(row(`${A}#m1`))
    const out = withOut.getByTestId('outside-col').querySelectorAll('[data-testid="outside"]')
    expect(out).toHaveLength(1)
    expect(out[0].textContent).toBe('1')
    expect(out[0].getAttribute('href')).toBe('/api/latest-comment?repo=a%2Fx&issue=1')
    const own = within(row(`${A}#m2`)).getByTestId('swatch').style.background
    expect((out[0] as HTMLElement).style.border).toBe(`1.5px solid ${own}`)
    // The outside blocker is not drawn twice: the bar holds only the milestone's own issue.
    expect(blocks(`${A}#m1`).map((b) => b.title)).toEqual(['2 title-2 · to do · waits on 1'])
    // Same fixed column on a row without outside blockers keeps the bars aligned.
    expect(within(row(`${A}#m2`)).getByTestId('outside-col').className).toBe(
      withOut.getByTestId('outside-col').className,
    )
    expect(within(row(`${A}#m2`)).queryAllByTestId('outside')).toHaveLength(0)
  })

  it('an outside blocker without issue data is drawn as a ready block', () => {
    view([repo(A, [iss(1, 1, [['z/q', 7]])], [ms(1, 0, 1)])])
    const out = within(row(`${A}#m1`)).getByTestId('outside')
    expect(out.getAttribute('data-state')).toBe('ready')
    expect(out.hasAttribute('data-needs-human')).toBe(false)
    // Not drawn twice: the bar holds only the milestone's own issue.
    expect(blocks(`${A}#m1`).map((b) => b.title)).toEqual(['1 title-1 · to do · waits on 7'])
  })

  // Outside blockers 11 to 14: 11 needs action, the rest to do; 13 and 14 fold into +2.
  const outsideOf = (highlight: Highlight | null, extra13: Partial<Issue> = {}) => {
    const by: Array<[string, number]> = [['a/y', 11], ['a/y', 12], ['a/y', 13], ['a/y', 14]]
    const other = [iss(11, null, [], { labels: ['needs_action'] }), iss(12, null), iss(13, null, [], extra13), iss(14, null)]
    view([repo(A, [iss(1, 1, by), iss(2, 1)], [ms(1, 0, 2)]), repo('a/y', other, [])], [A], [], highlight)
    const col = within(within(row(`${A}#m1`)).getByTestId('outside-col'))
    return {
      blocks: col.getAllByTestId('outside').map((b) => b.getAttribute('data-dimmed')),
      more: col.getByTestId('outside-more').getAttribute('data-dimmed'),
    }
  }

  it('dims an outside blocker on its own state, and +N only when none of its issues match', () => {
    expect(outsideOf(null)).toEqual({ blocks: ['false', 'false'], more: 'false' })
    cleanup()
    expect(outsideOf('needs_action')).toEqual({ blocks: ['false', 'true'], more: 'true' })
    cleanup()
    expect(outsideOf('needs_action', { labels: ['needs_action'] })).toEqual({ blocks: ['false', 'true'], more: 'false' })
  })

  // The controller mark shows only where its border shows; an outside block draws its own border instead.
  it('leaves controller out of the tooltip and highlight of an outside blocker and its +N', () => {
    expect(outsideOf('controller', { status: 'Controller' })).toEqual({ blocks: ['true', 'true'], more: 'true' })
    cleanup()
    view([repo(A, [iss(1, 1, [[A, 2]]), iss(2, 2, [], { status: 'Controller' })], [ms(1, 0, 1), ms(2, 0, 1)])])
    expect(within(row(`${A}#m1`)).getByTestId('outside').getAttribute('title')).toBe('2 title-2 · to do')
    expect(blocks(`${A}#m2`)[0].getAttribute('title')).toBe('2 title-2 · to do · controller')
  })

  it('keeps exactly the dated issues lit when dated is highlighted, in a bar and in the backlog', () => {
    const dated = { labels: ['blocked_external'], wait: { form: 'until', date: '2027-01-13' } }
    const blocked = { labels: ['blocked_external'] }
    view([repo(A, [iss(1, 1, [], dated), iss(2, 1, [], blocked), iss(7, null, [], dated), iss(8, null, [], blocked)], [ms(1, 0, 2)])], [A], [], 'dated', { backlogOpen: true })
    const lit = (el: HTMLElement) => within(el).getAllByTestId('block').map((b) => [b.textContent, b.getAttribute('data-dimmed')]).sort()
    expect(lit(row(`${A}#m1`))).toEqual([['1', 'false'], ['2', 'true']])
    expect(lit(screen.getByTestId('backlog'))).toEqual([['7', 'false'], ['8', 'true']])
  })

  it('dims the numbers after "to do:" along with their blocks', () => {
    barWidth = 20
    view([repo(A, [iss(1, 1), iss(2, 1, [], { status: 'In progress' })], [ms(1, 0, 2)])], [A], [], 'active')
    const numbers = Array.from(within(row(`${A}#m1`)).getByTestId('todo-list').querySelectorAll('b'))
    expect(numbers.map((b) => [b.textContent, b.getAttribute('data-dimmed')])).toEqual([['2', 'false'], ['1', 'true']])
  })

  it('caps outside blockers and folds the rest into +N in the same column', () => {
    const blockers = [1, 2, 3, 4, 5, 6, 7]
    const r = repo(
      A,
      [...blockers.map((n) => iss(n, null)), iss(10, 1, blockers.map((n) => [A, n] as [string, number])), iss(11, 2)],
      [ms(1, 0, 1), ms(2, 0, 1)],
    )
    view([r])
    const col = within(row(`${A}#m1`)).getByTestId('outside-col')
    expect(col.querySelectorAll('[data-testid="outside"]')).toHaveLength(2)
    const more = within(col).getByTestId('outside-more')
    expect(more.textContent).toBe('+5')
    expect(more.getAttribute('title')).toContain('3 title-3')
    expect(more.getAttribute('title')).toContain('7 title-7')
    expect(within(row(`${A}#m2`)).getByTestId('outside-col').className).toBe(col.className)
  })

  it('has no "to do:" line while the blocks carry their numbers', () => {
    const r = repo(A, [iss(1, 1), iss(2, 1)], [ms(1, 0, 2)])
    view([r])
    expect(blocks(`${A}#m1`).map((b) => b.textContent)).toEqual(['1', '2'])
    expect(within(row(`${A}#m1`)).queryByTestId('todo-list')).toBeNull()
  })

  it('gives the open blocks room for their number and narrows the done blocks when equal blocks are too narrow', () => {
    // Five equal blocks in 100 px: (100 - 4 * 2) / 5 = 18.4 px, too narrow. Two open blocks of
    // minLabelWidth (28) plus three done blocks of 3 px and the gaps: 56 + 9 + 8 = 73 px, which fits.
    const closed = [7, 8, 9].map((n) => ({ number: n, title: `c${n}`, url: `u${n}` }))
    const r = repo(A, [iss(1, 1), iss(2, 1)], [{ ...ms(1, 3, 2), closed }])
    barWidth = 100
    view([r])
    expect(blocks(`${A}#m1`).map((b) => [b.getAttribute('data-state'), b.textContent])).toEqual([
      ['done', ''],
      ['done', ''],
      ['done', ''],
      ['ready', '1'],
      ['ready', '2'],
    ])
    expect(blocks(`${A}#m1`)[3].style.width).toBe('28px')
    expect(within(row(`${A}#m1`)).queryByTestId('todo-list')).toBeNull()
  })

  describe('width of a blocked block', () => {
    const external = { labels: ['blocked_external'] }
    const dated = { labels: ['blocked_external'], wait: { form: 'until', date: '2027-01-13' } }
    const byNr = (key: string, nr: number) => blocks(key).find((b) => b.title.startsWith(`${nr} `)) as HTMLElement

    it('gives a blocked block 20 px more minimum in a roomy bar, keeps flex-1 and the clock, and gives needs action with a blockade the same', () => {
      const r = repo(
        A,
        [iss(1, 1, [], external), iss(2, 1), iss(3, 1, [], dated), iss(4, 1, [], { labels: ['needs_action', 'blocked_external'] })],
        [ms(1, 0, 4)],
      )
      view([r])
      const key = `${A}#m1`
      expect(byNr(key, 1).style.minWidth).toBe('48px')
      expect(byNr(key, 2).style.minWidth).toBe('28px')
      expect(byNr(key, 4).style.minWidth).toBe('48px')
      expect(byNr(key, 2).className.split(' ')).toContain('flex-1')
      expect(within(byNr(key, 3)).queryByTestId('sign-clock')).not.toBeNull()
    })

    it('gives a blocked open block 20 px more width when only the open blocks carry their number', () => {
      // Wide: open 48 + 28, three done blocks of 3 px and four gaps: 76 + 9 + 8 = 93 px, fits in 100.
      const closed = [7, 8, 9].map((n) => ({ number: n, title: `c${n}`, url: `u${n}` }))
      const r = repo(A, [iss(1, 1, [], external), iss(2, 1)], [{ ...ms(1, 3, 2), closed }])
      barWidth = 100
      view([r])
      expect(byNr(`${A}#m1`, 1).style.width).toBe('48px')
      expect(byNr(`${A}#m1`, 2).style.width).toBe('28px')
    })

    it('falls back to the width of now, with numbers and the right half without clock, when the wider blocks do not fit', () => {
      // Wide: 48 + 28 + 2 = 78 > 60; now: 28 + 28 + 2 = 58 fits.
      const r = repo(A, [iss(1, 1, [], dated), iss(2, 1)], [ms(1, 0, 2)])
      barWidth = 60
      view([r])
      const key = `${A}#m1`
      expect(blocks(key).map((b) => b.textContent).sort()).toEqual(['1', '2'])
      expect(byNr(key, 1).style.minWidth).toBe('28px')
      expect(within(byNr(key, 1)).queryByTestId('sign-right')).not.toBeNull()
      expect(within(byNr(key, 1)).queryByTestId('sign-clock')).toBeNull()
    })

    it('drops the numbers when not even the width of now fits', () => {
      const r = repo(A, [iss(1, 1, [], external), iss(2, 1)], [ms(1, 0, 2)])
      barWidth = 57
      view([r])
      expect(blocks(`${A}#m1`).map((b) => b.textContent)).toEqual(['', ''])
    })

    it('widens the outside column only when a shown outside blocker is blocked', () => {
      // minLabelWidth 28 + 20 for the sign, plus 7: 3 * 55 + 4 = 169 px.
      view([repo(A, [iss(1, 2, [], external), iss(2, 1, [[A, 1]])], [ms(1, 0, 1), ms(2, 0, 1)])])
      const col = within(row(`${A}#m1`)).getByTestId('outside-col')
      expect(col.style.width).toBe('169px')
      expect((within(col).getByTestId('outside') as HTMLElement).style.minWidth).toBe('55px')
    })

    it('gives every backlog block the same width with room for the sign once one is blocked', () => {
      view([repo(A, [iss(7, null, [], external), iss(8, null)], [])])
      const all = within(screen.getByTestId('backlog')).getAllByTestId('block')
      expect(all.map((b) => b.style.minWidth)).toEqual(['48px', '48px'])
      cleanup()
      view([repo(A, [iss(7, null), iss(8, null)], [])])
      const plain = within(screen.getByTestId('backlog')).getAllByTestId('block')
      expect(plain.map((b) => b.style.minWidth)).toEqual(['28px', '28px'])
    })
  })

  it('lists the open issues after "to do:" in block order, without outside blockers, once even the open blocks are too narrow for a number', () => {
    const r = repo(
      A,
      [iss(1, null), iss(2, 1, [[A, 1]]), iss(3, 1), iss(4, 1, [[A, 3]])],
      [ms(1, 0, 3)],
    )
    barWidth = 60
    view([r])
    const list = within(row(`${A}#m1`)).getByTestId('todo-list')
    expect(list.textContent).toBe('to do:324')
  })

  it('shows the percentage and the number of own open issues on the right', () => {
    const r = repo(A, [iss(1, null), iss(2, 1, [[A, 1]]), iss(3, 1)], [ms(1, 2, 2)])
    view([r])
    const right = within(row(`${A}#m1`))
    expect(right.getByText('50%')).toBeTruthy()
    expect(right.getByText('2 to do')).toBeTruthy()
  })

  it('marks a shaping milestone with one grey dashed border round the bar and a grey provisional percentage', () => {
    view([repo(A, [iss(1, 1)], [ms(1, 1, 1, 'Status: shaping')])])
    const r = within(row(`${A}#m1`))
    expect(r.getByTestId('bar').getAttribute('data-shaping')).toBe('true')
    expect(r.getByText('50%').className).toContain('text-muted')
    expect(r.getByText('provisional')).toBeTruthy()
    expect(r.queryByText('no issues yet')).toBeNull()
    expect(blocks(`${A}#m1`)).toHaveLength(1)
  })

  it('shows no issues yet in the empty bar of a milestone without issues', () => {
    view([repo(A, [], [ms(1, 0, 0)])])
    const r = within(row(`${A}#m1`))
    expect(r.getByText('no issues yet')).toBeTruthy()
    expect(r.getByTestId('bar').getAttribute('data-shaping')).toBe('true')
    expect(r.queryAllByTestId('block')).toHaveLength(0)
    expect(r.getByText('provisional')).toBeTruthy()
  })

  it('does not mark a shaped milestone', () => {
    view([repo(A, [iss(1, 1)], [ms(1, 1, 1)])])
    const r = within(row(`${A}#m1`))
    expect(r.getByTestId('bar').getAttribute('data-shaping')).toBe('false')
    expect(r.queryByText('provisional')).toBeNull()
  })

  it('sorts like sortMilestoneRows: shaped first, empty last', () => {
    const r = repo(
      A,
      [iss(1, 1), iss(2, 1), iss(3, 2)],
      [ms(1, 0, 2), ms(2, 0, 1), ms(3, 0, 0)],
    )
    view([r])
    const order = screen.getAllByTestId(/^ms-/).map((e) => e.getAttribute('data-testid'))
    expect(order).toEqual([`ms-${A}#m2`, `ms-${A}#m1`, `ms-${A}#m3`])
  })

  it('shows only rows of selected repos, and colours the swatch from the colors prop', () => {
    const rs = [
      repo(A, [iss(1, 1)], [ms(1, 0, 1)]),
      repo('a/y', [iss(1, 1)], [ms(1, 0, 1)]),
    ]
    const graph = buildGraph(rs, [])
    const colors = new Map([[`${A}#m1`, 'rgb(1, 2, 3)']])
    render(
      <QueryClientProvider client={newQueryClient()}>
        <MilestonesView graph={graph} repos={rs} selected={new Set([A])} colors={colors} />
      </QueryClientProvider>,
    )
    expect(screen.queryByTestId('ms-a/y#m1')).toBeNull()
    expect(within(row(`${A}#m1`)).getByTestId('swatch').getAttribute('style')).toContain('rgb(1, 2, 3)')
    expect(screen.getByTestId('view-milestones')).toBeTruthy()
  })

  describe('backlog', () => {
    const backlog = () => within(screen.getByTestId('backlog'))

    it('shows the open issues without a milestone in one last row, each with its number and link', () => {
      view([repo(A, [iss(7, null), iss(8, null, [], { status: 'In progress' }), iss(1, 1)], [ms(1, 0, 1)])], [A], [], null, { backlogOpen: true })
      expect(backlog().getAllByTestId('block').map((b) => [b.textContent, b.title, b.getAttribute('href')])).toEqual([
        ['8', '8 title-8 · active', '/api/latest-comment?repo=a%2Fx&issue=8'],
        ['7', '7 title-7 · to do', '/api/latest-comment?repo=a%2Fx&issue=7'],
      ])
      expect(backlog().getByText('no milestone · 1 active · 1 not yet')).toBeTruthy()
      expect(screen.getByTestId('view-milestones').lastElementChild).toBe(screen.getByTestId('backlog'))
    })

    it('widens a block for a five-digit number and keeps the fixed width below that', () => {
      view([repo(A, [iss(7, null), iss(12345, null, [], { labels: ['needs_session'] })], [])])
      const blocks = backlog().getAllByTestId('block')
      expect(blocks.map((b) => b.style.minWidth)).toEqual(['44px', '44px'])
      cleanup()
      view([repo(A, [iss(7, null), iss(1234, null)], [])])
      for (const b of backlog().getAllByTestId('block')) expect(b.className.split(' ')).toContain('w-10')
    })

    it('keeps the numbers and wraps when the blocks do not fit on one line', () => {
      barWidth = 20
      view([repo(A, Array.from({ length: 30 }, (_, i) => iss(i + 1, null)), [])])
      expect(backlog().getAllByTestId('block').every((b) => b.textContent !== '')).toBe(true)
      expect(backlog().getByTestId('backlog-blocks').className).toContain('flex-wrap')
    })

    it('names a closed milestone, and the repo when more than one is in view', () => {
      const closed = { milestone: { number: 2, state: 'closed', title: 'Old', url: 'u-old' } }
      view([repo(A, [iss(7, null, [], closed)], []), repo('b/y', [iss(7, null)], [])], [A, 'b/y'])
      expect(backlog().getAllByTestId('block').map((b) => b.title)).toEqual(['a/x 7 title-7 · to do · Old (closed)', 'b/y 7 title-7 · to do'])
    })

    it('is folded next to milestones: the counts without blocks, and a click asks to unfold it', () => {
      const onBacklogOpen = vi.fn()
      view([repo(A, [iss(7, null), iss(1, 1)], [ms(1, 0, 1)])], [A], [], null, { onBacklogOpen })
      expect(backlog().queryAllByTestId('block')).toHaveLength(0)
      expect(backlog().getByText('no milestone · 0 active · 1 not yet')).toBeTruthy()
      const button = backlog().getByRole('button', { name: 'Backlog', expanded: false })
      fireEvent.click(button)
      expect(onBacklogOpen).toHaveBeenCalledWith(true)
    })

    it('folds back on a click when it is open', () => {
      const onBacklogOpen = vi.fn()
      view([repo(A, [iss(7, null), iss(1, 1)], [ms(1, 0, 1)])], [A], [], null, { backlogOpen: true, onBacklogOpen })
      fireEvent.click(backlog().getByRole('button', { name: 'Backlog', expanded: true }))
      expect(onBacklogOpen).toHaveBeenCalledWith(false)
    })

    it('shows the issues open, without a fold or an empty state, when there is no milestone at all', () => {
      view([repo(A, [iss(7, null)], [])], [A], [], null, { backlogOpen: false, order: 'priority' })
      expect(backlog().getAllByTestId('block')).toHaveLength(1)
      expect(backlog().getByText('Open issues')).toBeTruthy()
      expect(backlog().queryByRole('button', { name: /Backlog/ })).toBeNull()
      expect(backlog().getByRole('button', { name: 'Judge now' })).toBeTruthy()
      expect(screen.queryByText('No open milestones.')).toBeNull()
      expect(screen.queryByRole('heading', { name: 'No priority yet' })).toBeNull()
    })

    it('gives each repo in view with a backlog its own suggestions panel, and none while folded', () => {
      const rs = [repo('b/y', [iss(7, null)], []), repo(A, [iss(8, null)], []), repo('c/z', [iss(9, 1)], [ms(1, 0, 1)])]
      view(rs, [A, 'b/y', 'c/z'], [], null, { backlogOpen: true })
      expect(screen.getAllByRole('region', { name: /^Suggestions/ }).map((p) => p.getAttribute('aria-label'))).toEqual(['Suggestions · b/y', 'Suggestions · a/x'])
      cleanup()
      view([repo(A, [iss(7, null), iss(1, 1)], [ms(1, 0, 1)])], [A], [], null, { backlogOpen: false })
      expect(screen.queryByRole('region', { name: /^Suggestions/ })).toBeNull()
    })

    it('has no row when every open issue has a milestone', () => {
      view([repo(A, [iss(1, 1)], [ms(1, 0, 1)])])
      expect(screen.queryByTestId('backlog')).toBeNull()
    })
  })

  it('orders the blocks by number on request, finished ones still first', () => {
    const m = { ...ms(1, 1, 3), closed: [{ number: 9, title: 'closed-9', url: 'u9' }] } as Milestone
    const r = repo(A, [iss(2, 1), iss(3, 1, [], { status: 'In progress' }), iss(1, 1, [[A, 2]]), iss(8, null), iss(7, null, [[A, 8]])], [m])
    const numbers = (el: HTMLElement) => within(el).getAllByTestId('block').map((b) => b.textContent)
    view([r], [A], [], null, { backlogOpen: true })
    expect([numbers(row(`${A}#m1`)), numbers(screen.getByTestId('backlog'))]).toEqual([['9', '3', '2', '1'], ['8', '7']])
    cleanup()
    view([r], [A], [], null, { backlogOpen: true, blockOrder: 'number' })
    expect([numbers(row(`${A}#m1`)), numbers(screen.getByTestId('backlog'))]).toEqual([['9', '1', '2', '3'], ['7', '8']])
  })

  describe('priority order', () => {
    const B = 'b/y'
    // Computed order is m3 (1 open), m1 (2 open), m2 (3 open), m4 (empty); ranks put m2 first.
    const ranked = () =>
      repo(
        A,
        [iss(1, 1), iss(2, 1), iss(3, 2), iss(4, 2), iss(5, 2), iss(6, 3)],
        [ms(1, 0, 2, 'Priority: 2'), ms(2, 0, 3, 'Pitch\nPriority: 1'), ms(3, 0, 1), ms(4, 0, 0)],
      )
    function prio(
      repos: Repo[],
      extra: { onMove?: (row: MilestoneRow, dir: 'up' | 'down') => void; pendingRepos?: Set<string>; order?: 'computed' | 'priority' } = {},
      selected: string[] = [A],
    ) {
      const graph = buildGraph(repos, [])
      return render(
        <MilestonesView
          graph={graph}
          repos={repos}
          selected={new Set(selected)}
          colors={new Map()}
          order={extra.order ?? 'priority'}
          onMove={extra.onMove ?? vi.fn()}
          pendingRepos={extra.pendingRepos ?? new Set()}
        />,
      )
    }
    const btn = (key: string, name: 'Up' | 'Down') =>
      within(row(key)).getByRole('button', { name: new RegExp(`${name}$`, 'i') }) as HTMLButtonElement
    const order = () => screen.getAllByTestId(/^ms-/).map((e) => e.getAttribute('data-testid'))

    it('lists ranked milestones first by place, unranked below in computed order', () => {
      prio([ranked()])
      expect(order()).toEqual([`ms-${A}#m2`, `ms-${A}#m1`, `ms-${A}#m3`, `ms-${A}#m4`])
    })

    it('keeps the computed order in Computed mode, without buttons or place', () => {
      prio([ranked()], { order: 'computed' })
      expect(order()).toEqual([`ms-${A}#m3`, `ms-${A}#m1`, `ms-${A}#m2`, `ms-${A}#m4`])
      expect(screen.queryAllByRole('button', { name: /up|down/i })).toHaveLength(0)
      expect(screen.queryAllByTestId('place')).toHaveLength(0)
    })

    it('shows the place in the repo next to the title, and no number without a rank', () => {
      prio([ranked()])
      expect(within(row(`${A}#m2`)).getByTestId('place').textContent).toBe('1')
      expect(within(row(`${A}#m1`)).getByTestId('place').textContent).toBe('2')
      expect(within(row(`${A}#m3`)).queryByTestId('place')).toBeNull()
      // A screen reader hears "place 1", not a bare number.
      expect(within(row(`${A}#m2`)).getByText(/place 1/).textContent).toBe(', place 1')
    })

    it('disables up on place 1, down on the last ranked and down without a rank', () => {
      prio([ranked()])
      expect(btn(`${A}#m2`, 'Up').disabled).toBe(true)
      expect(btn(`${A}#m2`, 'Down').disabled).toBe(false)
      expect(btn(`${A}#m1`, 'Up').disabled).toBe(false)
      expect(btn(`${A}#m1`, 'Down').disabled).toBe(true)
      expect(btn(`${A}#m3`, 'Up').disabled).toBe(false)
      expect(btn(`${A}#m3`, 'Down').disabled).toBe(true)
    })

    it('gives every button a name with its milestone title', () => {
      prio([ranked()])
      expect(within(row(`${A}#m1`)).getByRole('button', { name: 'M1 up' })).toBeTruthy()
      expect(within(row(`${A}#m2`)).getByRole('button', { name: 'M2 down' })).toBeTruthy()
    })

    it('calls onMove with the row and the direction of the clicked button', () => {
      const onMove = vi.fn<(row: MilestoneRow, dir: 'up' | 'down') => void>()
      prio([ranked()], { onMove })
      fireEvent.click(btn(`${A}#m1`, 'Up'))
      fireEvent.click(btn(`${A}#m2`, 'Down'))
      expect(onMove.mock.calls.map(([r, d]) => [r.repo, r.number, d])).toEqual([
        [A, 1, 'up'],
        [A, 2, 'down'],
      ])
    })

    it('disables every button of a repo with a running request, not those of another repo', () => {
      const other = repo(B, [], [ms(7, 1, 0, 'Priority: 1'), ms(8, 1, 0, 'Priority: 2')])
      prio([ranked(), other], { pendingRepos: new Set([A]) }, [A, B])
      for (const k of [`${A}#m1`, `${A}#m2`, `${A}#m3`]) {
        expect(btn(k, 'Up').disabled).toBe(true)
        expect(btn(k, 'Down').disabled).toBe(true)
      }
      expect(btn(`${B}#m8`, 'Up').disabled).toBe(false)
      expect(btn(`${B}#m7`, 'Down').disabled).toBe(false)
    })

    // The rows and the heading of the unranked part, top to bottom.
    const parts = () =>
      Array.from(screen.getByTestId('view-milestones').children).map((e) => e.getAttribute('data-testid') ?? e.textContent)

    it('sets the milestones without a rank and the backlog apart under "No priority yet"', () => {
      const r = ranked()
      prio([{ ...r, issues: [...(r.issues ?? []), iss(9, null)] }])
      expect(parts()).toEqual([`ms-${A}#m2`, `ms-${A}#m1`, 'No priority yet', `ms-${A}#m3`, `ms-${A}#m4`, 'backlog'])
      expect(screen.getByRole('heading', { name: 'No priority yet' })).toBeTruthy()
    })

    it('has no "No priority yet" when every milestone has a rank and the backlog is empty', () => {
      prio([repo(A, [iss(1, 1)], [ms(1, 0, 1, 'Priority: 1')])])
      expect(parts()).toEqual([`ms-${A}#m1`])
    })

    it.each(['priority', 'computed'] as const)('ends with the backlog as a plain row when no milestone has a rank (%s)', (order) => {
      prio([repo(A, [iss(1, 1), iss(9, null)], [ms(1, 0, 1)])], { order })
      expect(parts()).toEqual([`ms-${A}#m1`, 'backlog'])
    })

    it('sets the backlog apart with a bare line in Computed mode', () => {
      const r = ranked()
      prio([{ ...r, issues: [...(r.issues ?? []), iss(9, null)] }], { order: 'computed' })
      expect(parts()).toEqual([`ms-${A}#m3`, `ms-${A}#m1`, `ms-${A}#m2`, `ms-${A}#m4`, '', 'backlog'])
    })

    it('numbers places per repo when repos are mixed', () => {
      const other = repo(B, [], [ms(7, 1, 0, 'Priority: 5')])
      prio([ranked(), other], {}, [A, B])
      expect(within(row(`${B}#m7`)).getByTestId('place').textContent).toBe('1')
      expect(order()).toEqual([`ms-${B}#m7`, `ms-${A}#m2`, `ms-${A}#m1`, `ms-${A}#m3`, `ms-${A}#m4`])
    })
  })
})

describe('MilestonesView search', () => {
  // M1: #1 to do, #2 to do with label ui, #5 active with label ui, closed #6 "done-six"; #8 of M2
  // blocks #1, so it is an outside blocker of M1. #3 and #7 have no milestone.
  const REPOS = [
    repo(
      A,
      [
        iss(1, 1, [[A, 8]]),
        iss(2, 1, [], { label_names: ['ui'] }),
        iss(5, 1, [], { status: 'In progress', label_names: ['ui'] }),
        iss(8, 2),
        iss(3, null),
        iss(7, null),
      ],
      [{ ...ms(1, 1, 3), closed: [{ number: 6, title: 'done-six', url: 'u6' }] }, ms(2, 0, 1)],
    ),
  ]
  const show = (q: string, highlight: Highlight | null = null, extra: Partial<ViewProps> = {}) =>
    view(REPOS, [A], [], highlight, { search: parseQuery(q), backlogOpen: true, ...extra })
  const bar = () => within(row(`${A}#m1`)).getByTestId('bar')
  const order = () => within(bar()).getAllByTestId('block').map((b) => (b.getAttribute('title') ?? '').split(' ')[0])
  const lit = () =>
    within(bar())
      .getAllByTestId('block')
      .filter((b) => b.getAttribute('data-dimmed') === 'false')
      .map((b) => (b.getAttribute('title') ?? '').split(' ')[0])
  const backlogNrs = () => within(screen.getByTestId('backlog')).getAllByTestId('block').map((b) => b.textContent)

  it('lights the blocks the term finds, dims the rest and keeps every block in its place', () => {
    show('')
    const before = order()
    expect(lit()).toEqual(before)
    cleanup()
    show('title-2')
    expect(order()).toEqual(before)
    expect(lit()).toEqual(['2'])
  })

  it('finds a closed block on its number and on its title', () => {
    show('6')
    expect(lit()).toEqual(['6'])
    cleanup()
    show('SIX')
    expect(lit()).toEqual(['6'])
  })

  it('lights only what both the legend choice and the term keep', () => {
    show('ui', 'ready')
    expect(lit()).toEqual(['2'])
  })

  it('dims an outside blocker the term does not find', () => {
    const outside = () => within(row(`${A}#m1`)).getByTestId('outside').getAttribute('data-dimmed')
    show('title-8')
    expect(outside()).toBe('false')
    cleanup()
    show('title-1')
    expect(outside()).toBe('true')
  })

  it('keeps only the backlog blocks the term finds', () => {
    show('title-7')
    expect(backlogNrs()).toEqual(['7'])
  })

  it('opens a folded backlog while forced, with the button off, and asks nothing to store', () => {
    const onBacklogOpen = vi.fn()
    show('title-7', null, { backlogOpen: false, onBacklogOpen, forceOpen: { backlog: true, blockedExternal: false } })
    const button = within(screen.getByTestId('backlog')).getByRole('button', { name: 'Backlog' })
    expect(button.getAttribute('aria-expanded')).toBe('true')
    expect((button as HTMLButtonElement).disabled).toBe(true)
    expect(backlogNrs()).toEqual(['7'])
    fireEvent.click(button)
    expect(onBacklogOpen).not.toHaveBeenCalled()
  })
})
