import type { DepsOrder } from '@/components/priorities/layout'
import { WAIT_ORDER, type BlockOrder, type WaitKind } from './derive'

export type ViewId = 'deps' | 'milestones' | 'status'

export interface Prefs {
  view: ViewId
  msOrder: 'computed' | 'priority'
  depsOrder: DepsOrder
  // Milestones of the Status tab switched off; a milestone not listed is on, so a new one starts on.
  hiddenMilestones: string[]
  // Waits filter of the Status tab; null = every kind on.
  waits: WaitKind[] | null
  // Milestones: the order of the blocks in a row, and whether the backlog is unfolded.
  blockOrder: BlockOrder
  backlogOpen: boolean
  // The repo the Intent tab shows; '' = not chosen yet.
  repo: string
}

const KEY = 'lighthouse.priorities'
const DEPS_ORDERS: readonly DepsOrder[] = ['prio', 'weight', 'crossings']
const VIEWS: readonly ViewId[] = ['deps', 'milestones', 'status']

export function loadPrefs(): Prefs {
  const out: Prefs = { view: 'deps', msOrder: 'computed', depsOrder: 'prio', hiddenMilestones: [], waits: null, blockOrder: 'state', backlogOpen: false, repo: '' }
  try {
    const raw = localStorage.getItem(KEY)
    if (raw === null) return out
    const p = JSON.parse(raw) as { view?: unknown; msOrder?: unknown; depsOrder?: unknown; hiddenMilestones?: unknown; waits?: unknown; blockOrder?: unknown; backlogOpen?: unknown; repo?: unknown }
    // Legacy names of the Backlog tab, which is now a row of Milestones.
    const view = p.view === 'unassigned' || p.view === 'backlog' ? 'milestones' : p.view
    if (VIEWS.includes(view as ViewId)) out.view = view as ViewId
    if (p.msOrder === 'computed' || p.msOrder === 'priority') out.msOrder = p.msOrder
    if (DEPS_ORDERS.includes(p.depsOrder as DepsOrder)) out.depsOrder = p.depsOrder as DepsOrder
    if (p.blockOrder === 'state' || p.blockOrder === 'number') out.blockOrder = p.blockOrder
    out.backlogOpen = p.backlogOpen === true
    if (typeof p.repo === 'string') out.repo = p.repo
    if (Array.isArray(p.hiddenMilestones) && p.hiddenMilestones.every((m) => typeof m === 'string')) out.hiddenMilestones = p.hiddenMilestones as string[]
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
