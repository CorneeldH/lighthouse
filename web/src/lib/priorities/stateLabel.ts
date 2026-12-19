import type { IssueStateName } from './derive'

// The words of each state, shared by the legend, the status columns and the dependency tooltip.
export const STATE_LABEL: Record<IssueStateName, string> = {
  needs_session: 'needs session',
  ready: 'to do',
  active: 'active',
  needs_action: 'needs action',
  done: 'done',
}
