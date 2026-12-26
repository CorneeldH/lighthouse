import type { InboxData, InboxItem } from './api'

export interface EmptyText {
  what: string
  next: string
}

export interface StackView {
  // undefined while there is no answer yet.
  items: InboxItem[] | undefined
  empty: EmptyText
  note?: string
}

export interface InboxView {
  // Every repo of the answer, sorted: of both stacks and of the hidden counts.
  repos: string[]
  selected: Set<string>
  action: StackView
  session: StackView
}

// What an empty stack says when the repo filter hid its items: the next step is the filter (UI-16).
const FILTERED: EmptyText = { what: 'Nothing in the selected repos.', next: 'Switch on more repos in the Repos filter above.' }

const ACTION_EMPTY: EmptyText = {
  what: 'Nothing needs your action.',
  next: 'An open question an agent asks on its issue, or an issue handed back for you to do, appears here.',
}

const SESSION_EMPTY: EmptyText = {
  what: 'Nothing needs a session.',
  next: 'An issue that waits for a design or planning session with you appears here.',
}

// What the empty Needs session stack says when every issue it has falls outside the milestone focus.
const OUTSIDE: EmptyText = {
  what: 'Nothing needs a session in the milestones in focus.',
  next: 'Give a milestone a priority, or put the issue in a prioritised milestone, to see it here.',
}

// The line under Needs session that counts what the milestone focus leaves out.
function outsideNote(n: number): string | undefined {
  if (n === 0) return undefined
  return `${n} more outside the milestone focus: a repo with prioritised milestones shows only theirs, a repo with milestones but no priority only issues in a milestone.`
}

// Every repo of an answer, sorted: of both stacks and of the hidden counts.
function reposOf(data: InboxData | undefined): string[] {
  const items = [...(data?.needs_action ?? []), ...(data?.needs_session ?? [])]
  return [...new Set(items.map((i) => i.repo).concat((data?.needs_session_hidden ?? []).map((h) => h.repo)))].sort()
}

// The stacks as the reader sees them with the repos in `off` switched off. A repo with only hidden
// needs_session issues is an option too, so its count can be switched off. An empty stack that only
// the filter emptied says so, never "nothing needs you".
export function inboxView(data: InboxData | undefined, off: ReadonlySet<string>): InboxView {
  const action = data?.needs_action
  const session = data?.needs_session
  const counts = data?.needs_session_hidden ?? []
  const repos = reposOf(data)
  // With one repo there is no filter to show, so a choice stored for it never hides anything.
  const selected = new Set(repos.length > 1 ? repos.filter((r) => !off.has(r)) : repos)
  const filtering = selected.size < repos.length
  const keep = (items: InboxItem[] | undefined) => (items && filtering ? items.filter((i) => selected.has(i.repo)) : items)
  const emptied = (items: InboxItem[] | undefined) => filtering && (items?.length ?? 0) > 0
  const outside = counts.filter((h) => selected.has(h.repo)).reduce((n, h) => n + h.count, 0)
  return {
    repos,
    selected,
    action: { items: keep(action), empty: emptied(action) ? FILTERED : ACTION_EMPTY },
    session: {
      items: keep(session),
      // The focus says more than the filter: the selected repos do have issues, outside the focus.
      empty: outside > 0 ? OUTSIDE : emptied(session) ? FILTERED : SESSION_EMPTY,
      note: outsideNote(outside),
    },
  }
}
