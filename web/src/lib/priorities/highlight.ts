import type { IssueStateName } from './derive'

// What the reader can light up from the legend: a state, a blockade on any state, or a blockade
// with a wait date.
export type Highlight = IssueStateName | 'blocked' | 'dated'

// Whether an issue stays lit. Without a choice every issue does. A state matches whether or not the
// issue is blocked; blocked matches whatever the state is; dated only a dated blockade.
export function matchesHighlight(
  highlight: Highlight | null | undefined,
  issue: { state: IssueStateName; blocked: boolean; dated?: boolean },
): boolean {
  if (highlight === null || highlight === undefined) return true
  if (highlight === 'blocked') return issue.blocked
  if (highlight === 'dated') return issue.dated === true
  return issue.state === highlight
}
