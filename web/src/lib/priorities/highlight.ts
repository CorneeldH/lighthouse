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
  return highlight === 'blocked' ? issue.blocked : issue.state === highlight
}
