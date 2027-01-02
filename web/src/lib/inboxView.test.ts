import { describe, expect, it } from 'vitest'
import type { Finding, InboxData, InboxItem, Unchecked } from './api'
import { inboxView } from './inboxView'

const finding = (repo: string, issue: number): Finding => ({ rule: 'blocker-open', issue, repo, reason: 'r', fix: 'lighthouse x' })
const unchecked = (repo: string): Unchecked => ({ repo, rule: 'blocker-open', reason: 'geen forge' })

function data(over: Partial<InboxData>): InboxData {
  return {
    needs_action: [],
    needs_session: [],
    needs_action_blocked: 0,
    needs_session_blocked: 0,
    contradictions: [],
    contradictions_unchecked: [],
    filter: { milestone: 'all', priority: 'all' },
    hidden: [],
    sources: [
      { slug: 'o/a', state: 'ready', refreshing: false },
      { slug: 'o/b', state: 'ready', refreshing: false },
    ],
    ...over,
  }
}

const item = (over: Partial<InboxItem>): InboxItem => ({
  repo: 'o/a',
  number: 1,
  title: 't',
  url: 'u',
  question: '',
  need: '',
  answer_url: '',
  returned: '',
  blocked: false,
  has_milestone: false,
  blocked_by: [],
  prio_weight: 0,
  options: [],
  question_id: 0,
  ...over,
})

describe('inboxView blockade note', () => {
  it('puts the note under a stack that has items', () => {
    const v = inboxView(data({ needs_action: [item({})], needs_action_blocked: 2 }), new Set())
    expect(v.action.items).toHaveLength(1)
    expect(v.action.note).toBe('2 verborgen door een blokkade')
    expect(v.session.note).toBeUndefined()
  })

  it('an empty stack with blocked issues says how many instead of nothing', () => {
    const v = inboxView(data({ needs_session_blocked: 3 }), new Set())
    expect(v.session.empty.what).toBe('3 verborgen door een blokkade')
    expect(v.session.empty.what).not.toMatch(/Nothing/)
    expect(v.session.empty.next).not.toBe('')
    // The note replaces the empty text, so it is not said twice.
    expect(v.session.note).toBeUndefined()
    expect(v.action.empty.what).toBe('Nothing needs your action.')
  })

  it('has no note without blocked issues', () => {
    const v = inboxView(data({ needs_session: [item({})] }), new Set())
    expect(v.action.note).toBeUndefined()
    expect(v.session.note).toBeUndefined()
  })

  it('keeps the note under the pending text while a repo still loads', () => {
    const sources = [
      { slug: 'o/a', state: 'ready' as const, refreshing: false },
      { slug: 'o/b', state: 'loading' as const, refreshing: false },
    ]
    const v = inboxView(data({ sources, needs_action_blocked: 1 }), new Set())
    expect(v.action.empty.what).toMatch(/Nothing yet/)
    expect(v.action.note).toBe('1 verborgen door een blokkade')
  })

  it('says nothing of a milestone focus any more', () => {
    const v = inboxView(data({ needs_session_blocked: 1 }), new Set())
    expect(JSON.stringify(v)).not.toMatch(/focus/i)
  })
})

describe('inboxView repo selection of the counts', () => {
  it('an answer read with another repo selection shows no count, but keeps its items filtered', () => {
    // The answer counts o/b too; the reader has just switched o/b off and the new answer loads.
    const d = data({ needs_action: [item({ repo: 'o/a' }), item({ repo: 'o/b', number: 2 })], needs_action_blocked: 2, needs_session_blocked: 3 })
    const v = inboxView(d, new Set(['o/b']))
    expect(v.action.items?.map((i) => i.repo)).toEqual(['o/a'])
    expect(v.action.note).toBeUndefined()
    expect(v.session.note).toBeUndefined()
    expect(v.session.empty.what).not.toMatch(/verborgen door een blokkade/)
    expect(v.stale).toBe(false)
  })

  it('an answer read with the repo selection in force shows its count, whatever the order', () => {
    const three = [
      { slug: 'o/a', state: 'ready' as const, refreshing: false },
      { slug: 'o/b', state: 'ready' as const, refreshing: false },
      { slug: 'o/c', state: 'ready' as const, refreshing: false },
    ]
    const d = data({ sources: three, needs_action: [item({ repo: 'o/a' })], needs_action_blocked: 2, hidden: ['o/c', 'o/b'] })
    expect(inboxView(d, new Set(['o/b', 'o/c'])).action.note).toBe('2 verborgen door een blokkade')
    // Switching o/b back on is another selection too: the count lacks o/b.
    expect(inboxView(d, new Set(['o/c'])).action.note).toBeUndefined()
  })
})

describe('inboxView milestone and priority filters', () => {
  const items = [item({ number: 1, has_milestone: true, prio_weight: 3 }), item({ number: 2, has_milestone: false, prio_weight: 0 })]

  it('shows the items of an answer read with the filter in force, unfiltered by the browser', () => {
    const filter = { milestone: 'yes', priority: 'all' } as const
    const v = inboxView(data({ needs_session: items, needs_session_blocked: 2, filter }), new Set(), filter)
    expect(v.stale).toBe(false)
    expect(v.session.items?.map((i) => i.number)).toEqual([1, 2])
    expect(v.session.note).toBe('2 verborgen door een blokkade')
  })

  it('an answer read with another filter shows no items and no note: the stacks load', () => {
    const v = inboxView(data({ needs_session: items, needs_session_blocked: 2 }), new Set(), { milestone: 'yes', priority: 'all' })
    expect(v.stale).toBe(true)
    expect(v.session.items).toBeUndefined()
    expect(v.action.items).toBeUndefined()
    expect(v.session.note).toBeUndefined()
    // The repos and their filter stay, so the filter bar does not jump.
    expect(v.repos).toEqual(['o/a', 'o/b'])
  })

  it('[UI-16] a stack the filters emptied points at the filters', () => {
    const filter = { milestone: 'yes', priority: 'all' } as const
    const v = inboxView(data({ filter }), new Set(), filter)
    expect(v.action.empty.what).toMatch(/Milestone and Priority filters/)
    expect(v.action.empty.next).toMatch(/All/)
  })
})

describe('inboxView contradictions', () => {
  it('carries the findings and what could not be checked', () => {
    const v = inboxView(data({ contradictions: [finding('o/a', 1)], contradictions_unchecked: [unchecked('o/a')] }), new Set())
    expect(v.contradictions.items).toHaveLength(1)
    expect(v.contradictions.unchecked).toHaveLength(1)
  })

  it('has no items without findings, and survives missing arrays', () => {
    expect(inboxView(data({}), new Set()).contradictions.items).toEqual([])
    expect(inboxView(undefined, new Set()).contradictions).toEqual({ items: [], unchecked: [] })
    const nulls = { ...data({}), contradictions: null, contradictions_unchecked: null } as unknown as InboxData
    expect(inboxView(nulls, new Set()).contradictions.items).toEqual([])
  })

  it('filters findings and unchecked lines by repo', () => {
    const d = data({ contradictions: [finding('o/a', 1), finding('o/b', 2)], contradictions_unchecked: [unchecked('o/a'), unchecked('o/b')] })
    const v = inboxView(d, new Set(['o/b']))
    expect(v.contradictions.items.map((f) => f.repo)).toEqual(['o/a'])
    expect(v.contradictions.unchecked.map((u) => u.repo)).toEqual(['o/a'])
  })
})
