import { describe, expect, it } from 'vitest'
import type { Finding, InboxData, Unchecked } from './api'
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
    sources: [
      { slug: 'o/a', state: 'ready', refreshing: false },
      { slug: 'o/b', state: 'ready', refreshing: false },
    ],
    ...over,
  }
}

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
