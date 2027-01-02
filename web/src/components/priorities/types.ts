import type { Repo } from '@/api/lighthouse'
import type { DepsOrder } from './layout'
import type { BlockOrder, Graph, MilestoneRow, WaitKind } from '@/lib/priorities/derive'
import type { Highlight } from '@/lib/priorities/highlight'
import type { SearchQuery } from '@/lib/searchMatch'

// Shared by DepsView, MilestonesView and StatusView.
export interface ViewProps {
  graph: Graph
  repos: Repo[]
  selected: Set<string>
  // Key "<repo>#m<nr>" -> colour.
  colors: Map<string, string>
  // MilestonesView only: the order of the rows, and in 'priority' the up/down buttons.
  order?: 'computed' | 'priority'
  onMove?: (row: MilestoneRow, dir: 'up' | 'down') => void
  // MilestonesView only: the order of the blocks in a row, and the backlog, folded or not.
  blockOrder?: BlockOrder
  backlogOpen?: boolean
  onBacklogOpen?: (open: boolean) => void
  // DepsView only: how the nodes of a column are ordered.
  depsOrder?: DepsOrder
  // Repos with a rank write in flight: their buttons are off.
  pendingRepos?: Set<string>
  // StatusView and DepsView: keys of milestoneKey() and 'backlog'; null or absent = everything on.
  milestoneFilter?: ReadonlySet<string> | null
  // StatusView only: the kinds of wait to show; null or absent = every kind.
  waitFilter?: ReadonlySet<WaitKind> | null
  // The legend choice: every issue that does not match is dimmed; null or absent = none.
  highlight?: Highlight | null
  // The search term: Dependencies and Milestones dim what it does not find, Status and the backlog
  // leave it out; absent = no term.
  search?: SearchQuery
  // A folded part that holds a search hit is open while the term stands, its button off; the fold
  // the reader chose comes back with the term gone.
  forceOpen?: ForceOpen
}

export interface ForceOpen {
  backlog: boolean
  blockedExternal: boolean
}
