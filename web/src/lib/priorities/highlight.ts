import type { IssueStateName } from './derive'

// What the reader can light up from the legend: a state, or a blockade on any state.
export type Highlight = IssueStateName | 'blocked'

// Whether an issue stays lit. Without a choice every issue does. A state matches whether or not the
// issue is blocked; blocked matches whatever the state is.
export function matchesHighlight(
  highlight: Highlight | null | undefined,
  issue: { state: IssueStateName; blocked: boolean },
): boolean {
  if (highlight === null || highlight === undefined) return true
  return highlight === 'blocked' ? showsCross(issue) : issue.state === highlight
}

// Whether a blocked issue shows the cross. A needs action issue does not: that step can be taken
// now, whatever the issue waits on.
export function showsCross(issue: { state: IssueStateName; blocked: boolean }): boolean {
  return issue.blocked && issue.state !== 'needs_action'
}
