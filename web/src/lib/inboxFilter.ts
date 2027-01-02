import { useCallback, useMemo, useSyncExternalStore } from 'react'

// One filter with three states: both kinds of issue, only those that have the property, only
// those that do not. The server filters on it (`?milestone=yes|no`, `?priority=yes|no`).
export type Tri = 'all' | 'yes' | 'no'

export interface InboxFilter {
  // In a milestone or not.
  milestone: Tri
  // A priority weight above 0 or not.
  priority: Tri
}

const TRIS: readonly Tri[] = ['all', 'yes', 'no']
// The state that filters nothing.
export const ALL: Tri = 'all'

export const NO_FILTER: InboxFilter = { milestone: ALL, priority: ALL }

const KEY = 'lighthouse.inboxFilter'

const listeners = new Set<() => void>()
// The choice of this page when localStorage refuses it; null while localStorage holds the choice.
let unsaved: string | null = null

function read(): string | null {
  if (unsaved !== null) return unsaved
  try {
    return localStorage.getItem(KEY)
  } catch {
    return null
  }
}

const isTri = (v: unknown): v is Tri => TRIS.includes(v as Tri)

function parse(raw: string | null): InboxFilter {
  if (raw === null) return NO_FILTER
  try {
    const p = JSON.parse(raw) as Partial<Record<keyof InboxFilter, unknown>> | null
    return { milestone: isTri(p?.milestone) ? p.milestone : ALL, priority: isTri(p?.priority) ? p.priority : ALL }
  } catch {
    // Corrupt: no filter.
    return NO_FILTER
  }
}

function write(filter: InboxFilter): void {
  const raw = JSON.stringify(filter)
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

// Whether an item passes one filter, for the earlier answer shown while the filtered one loads.
function passes(tri: Tri, has: boolean): boolean {
  return tri === ALL || (tri === 'yes') === has
}

export function keepItem(filter: InboxFilter, item: { has_milestone: boolean; prio_weight: number }): boolean {
  return passes(filter.milestone, item.has_milestone) && passes(filter.priority, item.prio_weight > 0)
}

export const filtering = (filter: InboxFilter): boolean => filter.milestone !== ALL || filter.priority !== ALL

// The Milestone and Priority filters of the Inbox, kept across reloads like the Repos filter.
export function useInboxFilter(): { filter: InboxFilter; set: (key: keyof InboxFilter, value: Tri) => void } {
  const raw = useSyncExternalStore(subscribe, read)
  const filter = useMemo(() => parse(raw), [raw])
  const set = useCallback((key: keyof InboxFilter, value: Tri) => write({ ...parse(read()), [key]: value }), [])
  return { filter, set }
}
