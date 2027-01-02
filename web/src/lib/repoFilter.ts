import { useCallback, useMemo, useSyncExternalStore } from 'react'

const KEY = 'lighthouse.repos'
// Where the Inbox kept its own choice before the filter was shared; read until the first change.
const LEGACY_KEY = 'lighthouse.inbox'

const listeners = new Set<() => void>()
// The choice of this page when localStorage refuses it; null while localStorage holds the choice.
let unsaved: string | null = null

function read(): string | null {
  if (unsaved !== null) return unsaved
  try {
    return localStorage.getItem(KEY) ?? localStorage.getItem(LEGACY_KEY)
  } catch {
    return null
  }
}

function parse(raw: string | null): string[] {
  if (raw === null) return []
  try {
    const p = JSON.parse(raw) as { hidden?: unknown } | null
    if (Array.isArray(p?.hidden) && p.hidden.every((r) => typeof r === 'string')) return p.hidden as string[]
  } catch {
    // Corrupt: every repo on.
  }
  return []
}

// The stored hidden repos, for a reader that never writes the filter (the start of the Intent tab).
export function storedHidden(): string[] {
  return parse(read())
}

// The repo the Intent tab shows: the chosen one while the server still knows it, else the first one
// not hidden in the filter of the Inbox, else the first; '' only without any repo.
export function initialRepo(slugs: readonly string[], hidden: readonly string[], chosen: string): string {
  if (slugs.includes(chosen)) return chosen
  return slugs.find((s) => !hidden.includes(s)) ?? slugs[0] ?? ''
}

function write(hidden: ReadonlySet<string>): void {
  const raw = JSON.stringify({ hidden: [...hidden].sort() })
  try {
    localStorage.setItem(KEY, raw)
    unsaved = null
  } catch {
    unsaved = raw
  }
  listeners.forEach((notify) => notify())
}

// The storage event brings a change made in another browser tab.
function subscribe(notify: () => void): () => void {
  listeners.add(notify)
  window.addEventListener('storage', notify)
  return () => {
    listeners.delete(notify)
    window.removeEventListener('storage', notify)
  }
}

export interface RepoFilter {
  // The repos switched off, sorted. Stored as the hidden ones, not the shown ones, so a repo that is
  // added later starts on: no tab hides new work by default.
  hidden: string[]
  toggle: (repo: string) => void
  // Switches only `repos`: a stored repo the server no longer knows keeps its choice.
  setAll: (repos: readonly string[], on: boolean) => void
}

// The one repo filter of the UI: every tab with a Repos filter reads and changes this choice.
export function useRepoFilter(): RepoFilter {
  const raw = useSyncExternalStore(subscribe, read)
  const hidden = useMemo(() => parse(raw).sort(), [raw])
  const toggle = useCallback((repo: string) => {
    const next = new Set(parse(read()))
    if (!next.delete(repo)) next.add(repo)
    write(next)
  }, [])
  const setAll = useCallback((repos: readonly string[], on: boolean) => {
    const next = new Set(parse(read()))
    for (const r of repos) {
      if (on) next.delete(r)
      else next.add(r)
    }
    write(next)
  }, [])
  return { hidden, toggle, setAll }
}
