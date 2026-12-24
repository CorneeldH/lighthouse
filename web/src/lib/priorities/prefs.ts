import type { DepsOrder } from '@/components/priorities/layout'
import { WAIT_ORDER, type WaitKind } from './derive'

export type ViewId = 'deps' | 'milestones' | 'status'

export interface Prefs {
  view: ViewId
  // null = every repo on.
  repos: string[] | null
  msOrder: 'computed' | 'priority'
  depsOrder: DepsOrder
  // Milestone filter of the Status tab; null = every milestone on.
  milestones: string[] | null
  // Waits filter of the Status tab; null = every kind on.
  waits: WaitKind[] | null
}

const KEY = 'lighthouse.priorities'
const DEPS_ORDERS: readonly DepsOrder[] = ['prio', 'weight', 'crossings']
const VIEWS: readonly ViewId[] = ['deps', 'milestones', 'status']

export function loadPrefs(): Prefs {
  const out: Prefs = { view: 'deps', repos: null, msOrder: 'computed', depsOrder: 'prio', milestones: null, waits: null }
  try {
    const raw = localStorage.getItem(KEY)
    if (raw === null) return out
    const p = JSON.parse(raw) as { view?: unknown; repos?: unknown; msOrder?: unknown; depsOrder?: unknown; milestones?: unknown; waits?: unknown }
    // Legacy names of the Backlog tab, which is now a row of Milestones.
    const view = p.view === 'unassigned' || p.view === 'backlog' ? 'milestones' : p.view
    if (VIEWS.includes(view as ViewId)) out.view = view as ViewId
    if (p.msOrder === 'computed' || p.msOrder === 'priority') out.msOrder = p.msOrder
    if (DEPS_ORDERS.includes(p.depsOrder as DepsOrder)) out.depsOrder = p.depsOrder as DepsOrder
    if (Array.isArray(p.repos) && p.repos.every((r) => typeof r === 'string')) out.repos = p.repos as string[]
    if (Array.isArray(p.milestones) && p.milestones.every((m) => typeof m === 'string')) out.milestones = p.milestones as string[]
    if (Array.isArray(p.waits) && p.waits.every((w) => WAIT_ORDER.includes(w as WaitKind))) out.waits = p.waits as WaitKind[]
  } catch {
    // localStorage blocked or corrupt: the defaults stand.
  }
  return out
}

export function savePrefs(p: Prefs): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(p))
  } catch {
    // Not persisting is fine.
  }
}
