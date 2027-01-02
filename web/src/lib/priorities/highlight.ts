import type { IssueStateName } from './derive'
import { matchesSearch, type SearchDoc, type SearchQuery } from '../searchMatch'

// What the reader can light up from the legend: a state, a blockade of one kind on any state,
// a blockade with a wait date, or an issue that lies with the controller.
export type Highlight =
  | IssueStateName
  | 'blockedIssue'
  | 'blockedExternal'
  | 'dated'
  | 'controller'

// Whether an issue stays lit. Without a choice every issue does. A state matches whether or not the
// issue is blocked; a blockade kind matches the sign it draws, whatever the state; dated only a dated blockade; controller
// only an issue that lies with the controller. An optional search term narrows further: the issue
// stays lit only when it also matches the term (an empty term matches everything).
export function matchesHighlight(
  highlight: Highlight | null | undefined,
  issue: {
    state: IssueStateName
    blockedIssue: boolean
    blockedExternal: boolean
    dated?: boolean
    controller?: boolean
  },
  search?: { q: SearchQuery; doc: SearchDoc },
): boolean {
  if (search && !matchesSearch(search.q, search.doc)) return false
  if (highlight === null || highlight === undefined) return true
  if (highlight === 'blockedIssue') return showsSign(issue).left
  if (highlight === 'blockedExternal') return showsSign(issue).right
  if (highlight === 'dated') return showsSign(issue).clock
  if (highlight === 'controller') return issue.controller === true
  return issue.state === highlight
}

// Whether a block draws the controller border: only a to do or active issue that lies with the controller.
export function showsControllerBorder(issue: { state: IssueStateName; controller?: boolean }): boolean {
  return issue.controller === true && (issue.state === 'ready' || issue.state === 'active')
}

// The signs of a block: left for a blocked_issue, right for a blocked_external, the clock for a
// dated one (dated implies blocked_external). The one place that drops them on needs action, which
// can take its step now whatever it waits on; the raw flags stay in derive.ts.
export function showsSign(issue: {
  state: IssueStateName
  blockedIssue: boolean
  blockedExternal: boolean
  dated?: boolean
}): { left: boolean; right: boolean; clock: boolean } {
  if (issue.state === 'needs_action') return { left: false, right: false, clock: false }
  const clock = issue.dated === true
  return { left: issue.blockedIssue, right: issue.blockedExternal || clock, clock }
}
