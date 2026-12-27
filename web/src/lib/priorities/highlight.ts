import type { IssueStateName } from './derive'

// What the reader can light up from the legend: a state, a blockade on any state, a blockade
// with a wait date, or an issue that lies with the controller.
export type Highlight =
  | IssueStateName
  | 'blocked'
  | 'blockedIssue'
  | 'blockedExternal'
  | 'dated'
  | 'controller'

// Whether an issue stays lit. Without a choice every issue does. A state matches whether or not the
// issue is blocked; blocked matches whatever the state is; dated only a dated blockade; controller
// only an issue that lies with the controller.
export function matchesHighlight(
  highlight: Highlight | null | undefined,
  issue: {
    state: IssueStateName
    blocked?: boolean
    blockedIssue: boolean
    blockedExternal: boolean
    dated?: boolean
    controller?: boolean
  },
): boolean {
  if (highlight === null || highlight === undefined) return true
  if (highlight === 'blocked') return showsCross({ state: issue.state, blocked: issue.blocked ?? (issue.blockedIssue || issue.blockedExternal) })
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

// Whether a blocked issue shows the cross. A needs action issue does not: that step can be taken
// now, whatever the issue waits on.
export function showsCross(issue: { state: IssueStateName; blocked: boolean }): boolean {
  return issue.blocked && issue.state !== 'needs_action'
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
