import type { IssueStateName } from './derive'
import { STATE_LABEL } from './stateLabel'

// The tooltip of a block: the name, the state, controller and what the issue waits on, joined by ` · `. An
// issue outside the view has no known state, so it gets the name alone.
export function blockTitle(
  name: string,
  issue: { state: IssueStateName; waits: string | null; external?: boolean; controller?: boolean },
): string {
  const head = name.trim()
  if (issue.external) return head
  return [head, STATE_LABEL[issue.state], issue.controller ? 'controller' : null, issue.waits].filter((p) => p !== null).join(' · ')
}
