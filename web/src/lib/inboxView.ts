import type { Finding, InboxData, InboxItem, Unchecked } from './api'
import { sourcesSettled } from './sourcePoll'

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

// The Contradictions stack: there is no empty text, since the stack is absent without findings.
export interface ContradictionsView {
  items: Finding[]
  // What a rule could not check, for the repos read.
  unchecked: Unchecked[]
}

export interface InboxView {
  // Every repo the server reports, in its order: also one without items, or switched off.
  repos: string[]
  // The repos read: every repo except the switched-off ones.
  selected: Set<string>
  // Whether the reader can choose: more than one repo, or a repo switched off.
  filter: boolean
  action: StackView
  session: StackView
  contradictions: ContradictionsView
}

// What an empty stack says when the repo filter hid its items: the next step is the filter (UI-16).
const FILTERED: EmptyText = { what: 'Nothing in the selected repos.', next: 'Switch on more repos in the Repos filter above.' }

const ACTION_EMPTY: EmptyText = {
  what: 'Nothing needs your action.',
  next: 'An open question an agent asks on its issue, or an issue handed back for you to do, appears here.',
}

// What an empty stack says while the server reports no repo at all.
const NO_REPOS: EmptyText = { what: 'No repos configured.', next: 'Add repos under [dispatch] in host.toml, then reload the page.' }

// What an empty stack says when every repo is switched off.
const NONE: EmptyText = { what: 'No repo selected.', next: 'Switch on a repo in the Repos filter above.' }

// What an empty stack says while a requested repo loads, refreshes or failed: the stack may not be
// empty for long, so it never says that nothing needs you.
const PENDING: EmptyText = {
  what: 'Nothing yet in the repos read so far.',
  next: 'A repo that is still loading or failed to refresh is named above the stacks.',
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

// The text of an empty stack before its own: none when every requested repo is ready and current.
function sharedEmpty(data: InboxData | undefined, selected: ReadonlySet<string>): EmptyText | undefined {
  const sources = data?.sources ?? []
  if (sources.length === 0) return NO_REPOS
  if (selected.size === 0) return NONE
  return sourcesSettled(sources, selected) ? undefined : PENDING
}

// The empty texts of both stacks. A filter makes the stack point at the filter, the milestone focus
// of Needs session says more than that: the selected repos do have issues, outside the focus.
function emptyTexts(data: InboxData | undefined, selected: ReadonlySet<string>, filtering: boolean, outside: number): { action: EmptyText; session: EmptyText } {
  const shared = sharedEmpty(data, selected)
  if (shared !== undefined) return { action: shared, session: shared }
  const own = filtering ? FILTERED : undefined
  return { action: own ?? ACTION_EMPTY, session: outside > 0 ? OUTSIDE : (own ?? SESSION_EMPTY) }
}

// The findings and unchecked lines of the repos read; a null list is an empty one.
function contradictionsView(data: InboxData | undefined, selected: ReadonlySet<string>): ContradictionsView {
  return {
    items: (data?.contradictions ?? []).filter((f) => selected.has(f.repo)),
    unchecked: (data?.contradictions_unchecked ?? []).filter((u) => selected.has(u.repo)),
  }
}

// The stacks as the reader sees them with the repos in `off` switched off. The repos come from the
// sources, so a repo without items or switched off stays an option. The server leaves a switched-off
// repo out; the items are filtered here too, for the earlier answer shown while the new one loads.
// An empty stack says "nothing needs you" only when every requested repo is ready and current and
// no repo is switched off, since the stack cannot know what a switched-off repo holds.
export function inboxView(data: InboxData | undefined, off: ReadonlySet<string>): InboxView {
  const repos = (data?.sources ?? []).map((s) => s.slug)
  const selected = new Set(repos.filter((r) => !off.has(r)))
  const filtering = selected.size < repos.length
  const keep = (items: InboxItem[] | undefined) => (items && filtering ? items.filter((i) => selected.has(i.repo)) : items)
  const outside = (data?.needs_session_hidden ?? []).filter((h) => selected.has(h.repo)).reduce((n, h) => n + h.count, 0)
  const empty = emptyTexts(data, selected, filtering, outside)
  return {
    repos,
    selected,
    filter: repos.length > 1 || filtering,
    action: { items: keep(data?.needs_action), empty: empty.action },
    session: { items: keep(data?.needs_session), empty: empty.session, note: outsideNote(outside) },
    contradictions: contradictionsView(data, selected),
  }
}
