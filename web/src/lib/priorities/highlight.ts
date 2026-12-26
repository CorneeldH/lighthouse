import type { IssueStateName } from './derive'

// What the reader can light up from the legend: a state, a blockade on any state, a blockade
// with a wait date, or an issue that lies with the controller.
export type Highlight = IssueStateName | 'blocked' | 'dated' | 'controller'

// Whether an issue stays lit. Without a choice every issue does. A state matches whether or not the
// issue is blocked; blocked matches whatever the state is; dated only a dated blockade; controller
// only an issue that lies with the controller.
export function matchesHighlight(
  highlight: Highlight | null | undefined,
  issue: { state: IssueStateName; blocked: boolean; dated?: boolean; controller?: boolean },
): boolean {
  if (highlight === null || highlight === undefined) return true
  if (highlight === 'blocked') return showsCross(issue)
  if (highlight === 'dated') return issue.dated === true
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
