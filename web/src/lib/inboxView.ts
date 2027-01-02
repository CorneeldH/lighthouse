import type { Finding, InboxData, InboxItem, Unchecked } from './api'
import { filtering, NO_FILTER, sameFilter, type InboxFilter } from './inboxFilter'
import { sourcesSettled } from './sourcePoll'

export interface EmptyText {
  what: string
  next: string
}

export interface StackView {
  // undefined while there is no answer yet.
  items: InboxItem[] | undefined
  empty: EmptyText
  // The line under the stack that counts what a blockade keeps off it; absent when it is the
  // empty text itself, or when nothing is blocked.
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
  // The answer shown was read with another Milestone or Priority filter: the stacks load, since
  // only the server filters on those.
  stale: boolean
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

// What an empty stack says when the Milestone or Priority filter hid its items.
const TRI_FILTERED: EmptyText = {
  what: 'Nothing matches the Milestone and Priority filters.',
  next: 'Set Milestone and Priority to All above the stacks to see every issue.',
}

// The line that counts the issues a blockade keeps off a stack, in the words of the CLI.
const blockedNote = (n: number): string | undefined => (n > 0 ? `${n} verborgen door een blokkade` : undefined)

const BLOCKED_NEXT = 'A blocked issue shows here once its blockade is lifted.'

const SESSION_EMPTY: EmptyText = {
  what: 'Nothing needs a session.',
  next: 'An issue that waits for a design or planning session with you appears here.',
}

// The text of an empty stack before its own: none when every requested repo is ready and current.
function sharedEmpty(data: InboxData | undefined, selected: ReadonlySet<string>): EmptyText | undefined {
  const sources = data?.sources ?? []
  if (sources.length === 0) return NO_REPOS
  if (selected.size === 0) return NONE
  return sourcesSettled(sources, selected) ? undefined : PENDING
}

// The empty text a filter gives both stacks: the Repos filter first, then Milestone and Priority.
function ownEmpty(repoFiltering: boolean, filter: InboxFilter): EmptyText | undefined {
  if (repoFiltering) return FILTERED
  return filtering(filter) ? TRI_FILTERED : undefined
}

// One stack as the reader sees it. An empty stack says what the shared state says first (no repos,
// none selected, a repo still loading); then what a blockade hides, in place of its own text, since
// the stack is not empty for the reader's work; then what a filter hides; then its own text.
function stackView(items: InboxItem[] | undefined, blocked: number | undefined, shared: EmptyText | undefined, own: EmptyText): StackView {
  const note = blockedNote(blocked ?? 0)
  if (shared === undefined && note !== undefined && items?.length === 0) return { items, empty: { what: note, next: BLOCKED_NEXT } }
  return { items, empty: shared ?? own, note }
}

// Both stacks while the answer for the filter in force is still on its way: no items and no note.
const LOADING: { action: StackView; session: StackView } = { action: { items: undefined, empty: ACTION_EMPTY }, session: { items: undefined, empty: SESSION_EMPTY } }

// Whether the answer was read without exactly the repos in `off`: only then do its blocked counts
// belong to the repos the reader selected.
function sameRepos(data: InboxData | undefined, off: ReadonlySet<string>): boolean {
  const hidden = new Set(data?.hidden ?? [])
  return hidden.size === off.size && [...off].every((r) => hidden.has(r))
}

// Both stacks, with the items `keep` lets through. `counted` is false while the answer belongs to
// another repo selection: its counts are then unknown for the reader and no note is shown.
function stackViews(
  data: InboxData | undefined,
  keep: (items: InboxItem[] | undefined) => InboxItem[] | undefined,
  counted: boolean,
  shared: EmptyText | undefined,
  own: EmptyText | undefined,
): { action: StackView; session: StackView } {
  const count = (n: number | undefined) => (counted ? n : undefined)
  return {
    action: stackView(keep(data?.needs_action), count(data?.needs_action_blocked), shared, own ?? ACTION_EMPTY),
    session: stackView(keep(data?.needs_session), count(data?.needs_session_blocked), shared, own ?? SESSION_EMPTY),
  }
}

// The findings and unchecked lines of the repos read; a null list is an empty one.
function contradictionsView(data: InboxData | undefined, selected: ReadonlySet<string>): ContradictionsView {
  return {
    items: (data?.contradictions ?? []).filter((f) => selected.has(f.repo)),
    unchecked: (data?.contradictions_unchecked ?? []).filter((u) => selected.has(u.repo)),
  }
}

// The stacks as the reader sees them with the repos in `off` switched off and `filter` set. The
// repos come from the sources, so a repo without items or switched off stays an option. The server
// leaves a switched-off repo and a filtered item out and counts the blocked issues after both. The
// repos are filtered here too, for the earlier answer shown while the new one loads, but its
// blocked counts are not recomputed: they are left out until the answer for these repos is in. An
// earlier answer of another Milestone or Priority filter is never filtered here but shown as loading. An
// empty stack says "nothing needs you" only when every requested repo is ready and current and
// nothing is filtered, since the stack cannot know what a filter hides.
export function inboxView(data: InboxData | undefined, off: ReadonlySet<string>, filter: InboxFilter = NO_FILTER): InboxView {
  const repos = (data?.sources ?? []).map((s) => s.slug)
  const selected = new Set(repos.filter((r) => !off.has(r)))
  const repoFiltering = selected.size < repos.length
  const keep = (items: InboxItem[] | undefined) => (items && repoFiltering ? items.filter((i) => selected.has(i.repo)) : items)
  const stale = data !== undefined && !sameFilter(data.filter, filter)
  return {
    repos,
    selected,
    filter: repos.length > 1 || repoFiltering,
    ...(stale ? LOADING : stackViews(data, keep, sameRepos(data, off), sharedEmpty(data, selected), ownEmpty(repoFiltering, filter))),
    contradictions: contradictionsView(data, selected),
    stale,
  }
}
