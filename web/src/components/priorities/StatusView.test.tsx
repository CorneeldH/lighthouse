import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { Issue, Repo } from '@/api/lighthouse'
import { buildGraph, type WaitKind } from '@/lib/priorities/derive'
import { NO_MILESTONE_COLOR } from '@/lib/priorities/palette'
import { roleClass } from '@/components/role'
import { StatusView } from './StatusView'

afterEach(cleanup)

const A = 'a/x'
const B = 'b/y'
const M1 = { number: 1, state: 'open', title: 'M1', url: 'https://forge/m1' }
const M2 = { number: 2, state: 'open', title: 'M2', url: 'https://forge/m2' }
const iss = (number: number, over: Partial<Issue> = {}): Issue => ({
  number,
  title: `title-${number}`,
  url: `https://forge/${number}`,
  status: 'To do',
  labels: [],
  open_question: false,
  question_need: '',
  prio_weight: 0,
  factor: 0,
  blocked_by: null,
  ...over,
})
const closed = (nrs: number[]) =>
  nrs.map((n) => ({ number: n, title: `done-${n}`, url: `https://forge/${n}` }))
const repo = (slug: string, issues: Issue[], doneNrs: number[] = [], msNr = 1): Repo => ({
  slug,
  issues,
  milestones: doneNrs.length
    ? [{ number: msNr, title: `M${msNr}`, url: `https://forge/m${msNr}`, description: '', done: doneNrs.length, open: 0, closed: closed(doneNrs) }]
    : [],
})

function view(
  repos: Repo[],
  opts: { selected?: string[]; colors?: Map<string, string>; milestoneFilter?: ReadonlySet<string> | null; waitFilter?: ReadonlySet<WaitKind> | null } = {},
) {
  const graph = buildGraph(repos, [])
  return render(
    <StatusView
      graph={graph}
      repos={repos}
      selected={new Set(opts.selected ?? [A])}
      colors={opts.colors ?? new Map()}
      milestoneFilter={opts.milestoneFilter}
      waitFilter={opts.waitFilter}
    />,
  )
}
const col = (s: string) => screen.getByTestId(`status-column-${s}`)
const cardOf = (n: number) =>
  screen.getAllByTestId('status-card').find((c) => c.getAttribute('data-number') === String(n))!

describe('StatusView', () => {
  it('renders five columns in order with block, name and count, and no blocked column', () => {
    view([repo(A, [iss(1), iss(2)])])
    const cols = Array.from(screen.getByTestId('view-status').querySelectorAll('[data-testid^="status-column-"]'))
    expect(cols.map((c) => c.getAttribute('data-testid'))).toEqual(
      ['needs_session', 'ready', 'active', 'needs_action', 'done'].map((s) => `status-column-${s}`),
    )
    expect(within(col('needs_session')).getByText('needs session')).toBeTruthy()
    expect(within(col('ready')).getByText('to do')).toBeTruthy()
    expect(within(col('needs_action')).getByText('needs action')).toBeTruthy()
    expect(screen.getByTestId('status-count-ready').textContent).toBe('2')
    expect(screen.getByTestId('status-count-needs_session').textContent).toBe('0')
    expect(within(col('ready')).getAllByTestId('status-block').length).toBeGreaterThan(0)
  })

  it('links a card to its issue with a stripe in the milestone colour, grey without milestone', () => {
    view([repo(A, [iss(1, { milestone: M1 }), iss(2)])], { colors: new Map([['a/x#m1', 'rgb(1, 2, 3)']]) })
    const link = within(cardOf(1)).getByRole('link', { name: '1' })
    expect(link.getAttribute('href')).toBe('/api/latest-comment?repo=a%2Fx&issue=1')
    expect(within(cardOf(1)).getByText('title-1')).toBeTruthy()
    expect(within(cardOf(1)).getByTestId('status-stripe').getAttribute('style')).toContain('rgb(1, 2, 3)')
    expect(within(cardOf(2)).getByTestId('status-stripe').getAttribute('style')).toContain(NO_MILESTONE_COLOR)
  })

  it('separates a card by surface, not by border', () => {
    view([repo(A, [iss(1)])])
    const cls = cardOf(1).className.split(/\s+/)
    expect(cls).toContain('bg-surface-raised')
    expect(cls).not.toContain('border')
  })

  it('underlines the number only for needs_session and needs_action', () => {
    view([repo(A, [iss(5), iss(6, { labels: ['needs_session'] }), iss(7, { labels: ['needs_action'] })])])
    const num = (n: number) => within(cardOf(n)).getByRole('link', { name: String(n) })
    expect(num(5).getAttribute('data-underlined')).toBeNull()
    expect(num(6).getAttribute('data-underlined')).toBe('true')
    expect(num(7).getAttribute('data-underlined')).toBe('true')
  })

  it('underlines every number as a link and marks a human turn in the act colour', () => {
    view([repo(A, [iss(5), iss(6, { labels: ['needs_session'] })])])
    const num = (n: number) => within(cardOf(n)).getByRole('link', { name: String(n) })
    expect(num(5).className).toContain('underline')
    expect(num(5).className).toContain('text-link')
    expect(num(5).className).not.toContain('decoration-act-mark')
    expect(num(6).className).toContain('decoration-act-mark')
    expect(num(6).className).toContain('decoration-2')
    expect(num(6).className).not.toContain('decoration-1')
  })

  it('marks the column heading of a human turn in the act colour', () => {
    view([repo(A, [iss(6, { labels: ['needs_session'] })])])
    const heading = screen.getByText('needs session')
    expect(heading.className).toContain('decoration-act-mark')
  })

  it('shows a blocked card in its own column with a cross and what it waits on', () => {
    view([
      repo(A, [
        iss(1),
        iss(2, { blocked_by: [{ repo: A, issue: 1 }] }),
        iss(3, { labels: ['blocked_external'] }),
        iss(4, { labels: ['blocked_issue'] }),
      ]),
    ])
    expect(within(col('ready')).getAllByTestId('status-card')).toHaveLength(4)
    expect(within(cardOf(2)).getByTestId('status-waits').textContent).toBe('waits on 1')
    expect(within(cardOf(3)).getByTestId('status-waits').textContent).toBe('waits on external')
    expect(within(cardOf(4)).getByTestId('status-waits').textContent).toBe('waits on issue')
    expect(within(cardOf(2)).getByTestId('status-waits').className).toContain(roleClass('neutral'))
    expect(within(cardOf(1)).queryByTestId('status-waits')).toBeNull()
    expect(cardOf(2).querySelector('svg')).not.toBeNull()
    expect(cardOf(1).querySelector('svg')).toBeNull()
  })

  it('names the date of a dated blockade on the card, and hides it without dated in the filter', () => {
    const dated = [
      iss(1, { labels: ['blocked_external'], wait: { form: 'until', date: '2027-01-13' } }),
      iss(2, { labels: ['blocked_external'], wait: { form: 'check_on', date: '2027-01-13' } }),
      iss(3, { labels: ['blocked_external'] }),
    ]
    view([repo(A, dated)])
    expect(within(cardOf(1)).getByTestId('status-waits').textContent).toBe('waits until 2027-01-13')
    expect(within(cardOf(2)).getByTestId('status-waits').textContent).toBe('check on 2027-01-13')
    cleanup()
    view([repo(A, dated)], { waitFilter: new Set<WaitKind>(['none', 'issue', 'external']) })
    expect(screen.getAllByTestId('status-card').map((c) => c.getAttribute('data-number'))).toEqual(['3'])
    cleanup()
    view([repo(A, dated)], { waitFilter: new Set<WaitKind>(['external']) })
    expect(screen.getAllByTestId('status-card').map((c) => c.getAttribute('data-number'))).toEqual(['3'])
  })

  it('shows the runner, or none', () => {
    view([repo(A, [iss(1, { status: 'Controller' }), iss(2, { status: 'In progress' }), iss(3)])])
    expect(within(cardOf(1)).getByTestId('status-runner').textContent).toBe('controller')
    expect(within(cardOf(2)).getByTestId('status-runner').textContent).toBe('interactive')
    expect(within(cardOf(3)).queryByTestId('status-runner')).toBeNull()
  })

  it('shows 5 done cards and expands the rest on click', () => {
    view([repo(A, [], [1, 2, 3, 4, 5, 6, 7])])
    expect(within(col('done')).getAllByTestId('status-card')).toHaveLength(5)
    const more = screen.getByTestId('status-more')
    expect(more.textContent).toBe('+ 2 more')
    fireEvent.click(more)
    expect(within(col('done')).getAllByTestId('status-card')).toHaveLength(7)
    expect(screen.getByTestId('status-more').getAttribute('aria-expanded')).toBe('true')
    expect(screen.getByTestId('status-more').className).toContain('underline-offset-2')
    expect(screen.getByTestId('status-more').className).toContain('self-start text-xs')
    expect(screen.getByTestId('status-more').textContent).toBe('show less')
    fireEvent.click(screen.getByTestId('status-more'))
    expect(within(col('done')).getAllByTestId('status-card')).toHaveLength(5)
    expect(screen.getByTestId('status-more').getAttribute('aria-expanded')).toBe('false')
  })

  it('has no more-button at 5 done cards', () => {
    view([repo(A, [], [1, 2, 3, 4, 5])])
    expect(within(col('done')).getAllByTestId('status-card')).toHaveLength(5)
    expect(screen.queryByTestId('status-more')).toBeNull()
  })

  it('shows an empty-state line and no list for an empty column', () => {
    view([repo(A, [iss(1)])])
    expect(within(col('needs_session')).queryByRole('list')).toBeNull()
    expect(within(col('needs_session')).getByTestId('status-empty')).toBeTruthy()
  })

  it('hides cards of a milestone that is not in the filter', () => {
    view([repo(A, [iss(1, { milestone: M1 }), iss(2, { milestone: M2 })], [9], 2)], {
      milestoneFilter: new Set(['a/x#m1']),
    })
    expect(screen.queryAllByTestId('status-card').map((c) => c.getAttribute('data-number'))).toEqual(['1'])
  })

  it('shows no cards, open or done, for a repo that is not selected', () => {
    view([repo(A, [iss(1)]), repo(B, [iss(2)], [9])], { selected: [A] })
    expect(screen.queryAllByTestId('status-card').map((c) => c.getAttribute('data-number'))).toEqual(['1'])
  })
})
