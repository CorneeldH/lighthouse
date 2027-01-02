import { useCallback, useState } from 'react'
import type { Repo } from '@/api/lighthouse'

// The search term of the Priorities tab lives in the address as `pq`, never in the prefs or in
// localStorage: a link or a reload keeps it, a new visit starts without it.
const PARAM = 'pq'

function readPq(): string {
  return new URLSearchParams(window.location.search).get(PARAM) ?? ''
}

// Replaces the address in place, as the tab bar does with its hash: the other parameters and the
// hash stay, and an empty term drops `pq` instead of leaving `?pq=`.
function writePq(raw: string): void {
  const params = new URLSearchParams(window.location.search)
  if (raw.trim() === '') params.delete(PARAM)
  else params.set(PARAM, raw)
  const search = params.toString()
  history.replaceState(null, '', `${window.location.pathname}${search === '' ? '' : `?${search}`}${window.location.hash}`)
}

export function usePq(): [raw: string, setRaw: (v: string) => void] {
  const [raw, setState] = useState(readPq)
  const setRaw = useCallback((v: string) => {
    setState(v)
    writePq(v)
  }, [])
  return [raw, setRaw]
}

// One link per selected repo that knows its forge search: `{q}` in its search_url becomes the
// encoded term. A repo without a search_url gets no link; the empty state names it in its text.
export function forgeSearchLinks(repos: Repo[], selected: ReadonlySet<string>, term: string): { label: string; href: string }[] {
  const encoded = encodeURIComponent(term.trim())
  return repos
    .filter((r) => selected.has(r.slug) && r.search_url !== '')
    .map((r) => ({ label: r.slug, href: r.search_url.replaceAll('{q}', encoded) }))
}
