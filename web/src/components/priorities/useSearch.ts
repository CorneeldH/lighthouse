import { type KeyboardEvent, useMemo } from 'react'
import type { Repo } from '@/api/lighthouse'
import {
  backlogBlocks,
  depsSplit,
  docOfNode,
  hasVisibleMatch,
  milestoneRows,
  searchTotals,
  statusBoard,
  type Graph,
  type SearchView,
  type WaitKind,
} from '@/lib/priorities/derive'
import { usePq } from '@/lib/priorities/searchParam'
import { hasQuery, matchesSearch, parseQuery, type SearchDoc, type SearchQuery } from '@/lib/searchMatch'
import type { ForceOpen } from './types'

// What the tab has in view: the repos of the answer, the graph and the filters of the toolbar.
export interface SearchScope {
  repos: Repo[]
  graph: Graph
  selected: ReadonlySet<string>
  milestoneFilter: ReadonlySet<string>
  waitFilter: ReadonlySet<WaitKind>
}

const inView = (s: SearchScope): Repo[] => s.repos.filter((r) => s.selected.has(r.slug))

// The docs a view counts for its line `n of m found` (see searchTotals): Dependencies its ready and
// stuck issues; Milestones every block of its bars, open and closed, plus the backlog; Status its
// open cards only.
// The docs of the cards on the board: an open card from its graph node, a closed one from the card
// itself (number, title, repo, milestone; no labels), as docOfClosed does in derive.ts.
function statusDocs(s: SearchScope, withDone: boolean): SearchDoc[] {
  return statusBoard(inView(s), s.graph, s.milestoneFilter, s.waitFilter)
    .columns.filter((c) => withDone || c.state !== 'done')
    .flatMap((c) => c.cards)
    .flatMap((c) => {
      const n = s.graph.nodes.get(c.key)
      if (n !== undefined) return [docOfNode(n)]
      return withDone ? [{ repo: c.repo, number: c.number, title: c.title, milestone: c.milestone?.title ?? null, labels: [] }] : []
    })
}

const DOCS: Record<SearchView, (s: SearchScope) => SearchDoc[]> = {
  deps: (s) => {
    const { ready, stuck } = depsSplit(s.repos, s.graph, s.selected, s.milestoneFilter)
    return [...ready, ...stuck].map(docOfNode)
  },
  milestones: (s) => [
    ...milestoneRows(inView(s), s.graph).flatMap((r) => r.blocks.map((b) => b.doc)),
    ...backlogBlocks(s.graph, s.selected).map((b) => b.doc),
  ],
  status: (s) => statusDocs(s, false),
}

// Everything in view that can hold a hit, open and closed: what the empty state asks about. Only
// Status differs from the counted docs (it shows its done column too).
const VISIBLE: Record<SearchView, (s: SearchScope) => SearchDoc[]> = {
  ...DOCS,
  status: (s) => statusDocs(s, true),
}

const NOT_FORCED: ForceOpen = { backlog: false, blockedExternal: false }

// A folded part opens only for a hit inside it: the backlog of Milestones, Blocked external of
// Dependencies.
function forceOpenOf(s: SearchScope, q: SearchQuery): ForceOpen {
  if (!hasQuery(q)) return NOT_FORCED
  const { stuck } = depsSplit(s.repos, s.graph, s.selected, s.milestoneFilter)
  return {
    backlog: backlogBlocks(s.graph, s.selected, q).length > 0,
    blockedExternal: stuck.some((n) => matchesSearch(q, docOfNode(n))),
  }
}

export interface Search {
  // The term as typed, and the keystroke that changes it.
  raw: string
  setRaw: (v: string) => void
  // Escape in the field: clears a term (whitespace alone is none) and marks the key as handled; in an empty field it passes,
  // so the legend listener drops the legend choice with the same key.
  onEscape: (e: KeyboardEvent) => void
  q: SearchQuery
  // Found of total in the view; null without a term.
  totals: { found: number; total: number } | null
  forceOpen: ForceOpen
  // A term that finds nothing in view: the view gives way to the empty state.
  noMatch: boolean
}

// The search of the Priorities tab: the term in the address, what it finds in the view, and which
// folded parts it opens.
export function useSearch(view: SearchView, scope: SearchScope): Search {
  const [raw, setRaw] = usePq()
  const q = useMemo(() => parseQuery(raw), [raw])
  const { repos, graph, selected, milestoneFilter, waitFilter } = scope
  const totals = useMemo(() => {
    if (!hasQuery(q)) return null
    return searchTotals(view, DOCS[view]({ repos, graph, selected, milestoneFilter, waitFilter }), q)
  }, [view, q, repos, graph, selected, milestoneFilter, waitFilter])
  const forceOpen = useMemo(
    () => forceOpenOf({ repos, graph, selected, milestoneFilter, waitFilter }, q),
    [q, repos, graph, selected, milestoneFilter, waitFilter],
  )
  const noMatch = useMemo(
    () => !hasVisibleMatch(view, VISIBLE[view]({ repos, graph, selected, milestoneFilter, waitFilter }), q),
    [view, q, repos, graph, selected, milestoneFilter, waitFilter],
  )
  const onEscape = (e: KeyboardEvent) => {
    if (!hasQuery(q)) return
    e.preventDefault()
    setRaw('')
  }
  return { raw, setRaw, onEscape, q, totals, forceOpen, noMatch }
}
