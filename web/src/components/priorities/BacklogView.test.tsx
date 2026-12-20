import { cleanup, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { roleClass } from '@/components/role'
import type { Issue, Repo } from '@/api/lighthouse'
import { buildGraph } from '@/lib/priorities/derive'
import { BacklogView } from './BacklogView'

afterEach(cleanup)

const A = 'a/x'
const B = 'b/y'
const iss = (
  number: number,
  by: Array<[string, number]> = [],
  milestone?: { number: number; state: string; title: string; url: string },
  over: Partial<Issue> = {},
): Issue => ({
  number,
  title: `title-${number}`,
  url: `https://forge/${number}`,
  status: 'To do',
  labels: [],
  open_question: false,
  question_need: '',
  prio_weight: 0,
  factor: 0,
  blocked_by: by.length ? by.map(([r, i]) => ({ repo: r, issue: i })) : null,
  ...(milestone ? { milestone } : {}),
  ...over,
})
const repo = (slug: string, issues: Issue[]): Repo => ({ slug, issues, milestones: [] })

function view(repos: Repo[], selected: string[] = [A]) {
  const graph = buildGraph(repos, [])
  return render(
    <BacklogView graph={graph} repos={repos} selected={new Set(selected)} colors={new Map()} />,
  )
}
const rows = () => screen.queryAllByTestId('backlog-row')

describe('BacklogView', () => {
  it('shows number as forge link and title per open issue without milestone', () => {
    view([repo(A, [iss(5, []), iss(6, [], { number: 1, state: 'open', title: 'M1', url: 'u-m1' })])])
    expect(rows()).toHaveLength(1)
    const link = screen.getByRole('link', { name: '5' })
    expect(link.getAttribute('href')).toBe('/api/latest-comment?repo=a%2Fx&issue=5')
    expect(screen.getByText('title-5')).toBeTruthy()
  })

  it('separates a row by surface, not by border', () => {
    view([repo(A, [iss(5, [])])])
    const cls = rows()[0].className.split(/\s+/)
    expect(cls).toContain('bg-surface-raised')
    expect(cls).not.toContain('border')
  })

  it('links the title of a closed milestone and names it closed; no milestone link without one', () => {
    view([
      repo(A, [
        iss(5, [], { number: 2, state: 'closed', title: 'Old', url: 'https://forge/m2' }),
        iss(6),
        iss(7, [], { number: 3, state: 'closed', title: 'NoUrl', url: '' }),
      ]),
    ])
    const byNr = (n: number) => rows().find((r) => within(r).queryByText(`title-${n}`))!
    const link = within(byNr(5)).getByRole('link', { name: 'Old' })
    expect(link.getAttribute('href')).toBe('https://forge/m2')
    expect(link.getAttribute('target')).toBe('_blank')
    expect(byNr(5).textContent).toContain('Old · closed')
    expect(within(byNr(6)).getAllByRole('link')).toHaveLength(1)
    expect(within(byNr(7)).queryByRole('link', { name: 'NoUrl' })).toBeNull()
    expect(byNr(7).textContent).toContain('NoUrl · closed')
  })

  it('shows a status block per row, with the state of the node', () => {
    view([repo(A, [iss(5), iss(6, [], undefined, { labels: ['needs_session'] })])])
    const state = (n: number) =>
      within(rows().find((r) => within(r).queryByText(`title-${n}`))!).getByTestId('backlog-status').getAttribute('data-state')
    expect(state(5)).toBe('ready')
    expect(state(6)).toBe('needs_session')
  })

  it('underlines the number only for needs_session and needs_action', () => {
    view([repo(A, [iss(5), iss(6, [], undefined, { labels: ['needs_session'] }), iss(7, [], undefined, { labels: ['needs_action'] })])])
    const num = (n: number) => screen.getByRole('link', { name: String(n) })
    expect(num(5).getAttribute('data-underlined')).toBeNull()
    expect(num(6).getAttribute('data-underlined')).toBe('true')
    expect(num(7).getAttribute('data-underlined')).toBe('true')
  })

  it('underlines every number as a link and marks a human turn in the act colour', () => {
    view([repo(A, [iss(5), iss(6, [], undefined, { labels: ['needs_session'] })])])
    const num = (n: number) => screen.getByRole('link', { name: String(n) })
    expect(num(5).className).toContain('underline')
    expect(num(5).className).toContain('text-link')
    expect(num(5).className).not.toContain('decoration-act-mark')
    expect(num(6).className).toContain('decoration-act-mark')
    expect(num(6).className).toContain('decoration-2')
    expect(num(6).className).not.toContain('decoration-1')
  })

  it('names the relation with the related number', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]]), iss(3, [[A, 44]]), iss(44)])])
    const byNr = (n: number) => rows().find((r) => within(r).queryByText(`title-${n}`))!
    expect(within(byNr(1)).getByText('blocks 2')).toBeTruthy()
    expect(within(byNr(2)).getByText('waits on 1')).toBeTruthy()
    expect(within(byNr(3)).getByText('waits on 44')).toBeTruthy()
    expect(within(byNr(44)).getByText('blocks 3')).toBeTruthy()
  })

  it('draws the relation pill neutral, not as a meaning colour', () => {
    view([repo(A, [iss(1), iss(2, [[A, 1]])])])
    const pill = screen.getByText('waits on 1')
    expect(pill.className).toContain(roleClass('neutral'))
    expect(pill.getAttribute('style')).toBeNull()
  })

  it('lists issues with a relation first, then number descending', () => {
    view([repo(A, [iss(9), iss(8), iss(1), iss(2, [[A, 1]])])])
    const order = rows().map((r) => r.getAttribute('data-number'))
    expect(order).toEqual(['2', '1', '9', '8'])
  })

  it('marks an open issue in a closed milestone with the title and the word closed', () => {
    view([repo(A, [iss(7, [], { number: 3, state: 'closed', title: 'Old one', url: 'u-old' })])])
    const r = rows()[0]
    expect(r.textContent).toContain('Old one · closed')
    expect(within(r).getByTestId('backlog-status')).toBeTruthy()
  })

  it('shows no milestone label for an issue without any milestone', () => {
    view([repo(A, [iss(7)])])
    expect(within(rows()[0]).queryByText(/closed/)).toBeNull()
  })

  it('hides unselected repos only', () => {
    view([repo(A, [iss(1)]), repo(B, [iss(2)])], [B])
    expect(rows()).toHaveLength(1)
    expect(screen.getByText('title-2')).toBeTruthy()
    expect(screen.queryByText('title-1')).toBeNull()
  })

  it('says one sentence and no list when there are none', () => {
    view([repo(A, [iss(1, [], { number: 1, state: 'open', title: 'M1', url: 'u-m1' })])])
    expect(screen.getByText('No open issues in the backlog.')).toBeTruthy()
    expect(screen.queryByRole('list')).toBeNull()
    expect(rows()).toHaveLength(0)
  })

  it('has a view root, no drag handles and no suggestions', () => {
    view([repo(A, [iss(1)])])
    const root = screen.getByTestId('view-backlog')
    expect(root.querySelector('[draggable]')).toBeNull()
    expect(root.querySelector('button, select')).toBeNull()
  })
})
