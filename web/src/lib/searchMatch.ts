// Pure matcher for the Priorities search box. Plain substring compare: the user term is
// never turned into a RegExp.

export type SearchDoc = {
  repo: string
  number: number
  title: string
  milestone: string | null
  labels: string[]
}

export type SearchQuery =
  | { kind: 'none' }
  | { kind: 'number'; number: number; repo?: string }
  | { kind: 'text'; text: string; number?: number }

// No term: matches everything.
export const NO_QUERY: SearchQuery = { kind: 'none' }

const BARE_NUMBER = /^#?(\d+)$/
const REPO_NUMBER = /^([\w.-]+(?:\/[\w.-]+)*)#(\d+)$/

export function parseQuery(raw: string): SearchQuery {
  const s = raw.trim()
  if (s === '') return { kind: 'none' }
  const bare = BARE_NUMBER.exec(s)
  if (bare) return { kind: 'text', text: bare[1], number: Number(bare[1]) }
  const withRepo = REPO_NUMBER.exec(s)
  if (withRepo) return { kind: 'number', number: Number(withRepo[2]), repo: withRepo[1] }
  return { kind: 'text', text: s.toLowerCase() }
}

export function hasQuery(q: SearchQuery): boolean {
  return q.kind !== 'none'
}

function repoMatches(given: string, repo: string): boolean {
  const r = repo.toLowerCase()
  const g = given.toLowerCase()
  return r === g || r.endsWith(`/${g}`)
}

export function isNumberHit(q: SearchQuery, d: SearchDoc): boolean {
  if (q.kind === 'number') {
    return d.number === q.number && (q.repo === undefined || repoMatches(q.repo, d.repo))
  }
  if (q.kind === 'text') return q.number !== undefined && d.number === q.number
  return false
}

export function matchesSearch(q: SearchQuery, d: SearchDoc): boolean {
  if (q.kind === 'none') return true
  if (q.kind === 'number') return isNumberHit(q, d)
  if (isNumberHit(q, d)) return true
  return (
    d.title.toLowerCase().includes(q.text) ||
    (d.milestone?.toLowerCase().includes(q.text) ?? false) ||
    d.labels.some((l) => l.toLowerCase().includes(q.text))
  )
}
