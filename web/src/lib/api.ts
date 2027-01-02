import {
  type BrakeSeenRequest,
  type DeferredView,
  type Fault,
  type Failure,
  type Leftover,
  getBrakeFaults,
  getCleanup,
  getHealth,
  getInbox,
  getLevelRepos,
  getDirection,
  getPriorities,
  getQuestions,
  getReturned,
  getTelemetryComponents,
  getTelemetryCoverage,
  getTelemetryTimeline,
  getTelemetryTrajectories,
  getTelemetryTrajectory,
  getRuns,
  getScheduledFailures,
  getSettings,
  getSteer,
  getUsage,
  postBrakeSeen,
  postInboxAnswer,
  postInboxDone,
  postMilestoneRanks,
  postScheduledSeen,
  postSettings,
  postSettingsDiscard,
  postSettingsPr,
  type PRInfo,
  type SettingRequest,
  type Settings,
  type ScheduledSeenRequest,
  type RankChange,
  type Issue,
  type ComponentsReport,
  type CoverageReport,
  type Detail,
  type Blocker,
  type HealthOutputBody,
  type InboxBody,
  type Finding,
  type InboxAnswerRequest,
  type InboxDoneRequest,
  type InboxRole,
  type InboxItem as GeneratedInboxItem,
  type LevelRepo,
  type DirectionOutputBody,
  type LevelReposOutputBody,
  type SteerOutputBody,
  type ListRow,
  type TimelineReport,
  type Milestone,
  type Question,
  type Repo,
  type Report,
  type Returned,
  type Run,
  type Waiting,
  type WaitingView,
  type SourceStatus,
  type RunView,
  type Unchecked,
  type GetInboxParams,
} from '@/api/lighthouse'
import { ALL, NO_FILTER, type InboxFilter } from './inboxFilter'

export class ApiError extends Error {
  readonly status: number
  readonly detail: string

  constructor(status: number, detail: string) {
    super(detail === '' ? `HTTP ${status}` : detail)
    this.name = 'ApiError'
    this.status = status
    this.detail = detail
  }
}

interface Result {
  status: number
  data: unknown
}

function detailOf(data: unknown): string {
  if (typeof data === 'object' && data !== null && 'detail' in data) {
    const { detail } = data as { detail: unknown }
    if (typeof detail === 'string') return detail
  }
  return ''
}

// The orval functions parse the body before they return the status, so a body
// that is not JSON (a proxy answering with HTML) throws a SyntaxError.
async function call<T extends Result>(request: () => Promise<T>): Promise<T> {
  let res: T
  try {
    res = await request()
  } catch (err) {
    if (err instanceof SyntaxError) throw new ApiError(0, 'invalid response')
    throw err
  }
  if (res.status < 200 || res.status > 299) throw new ApiError(res.status, detailOf(res.data))
  return res
}

export async function fetchQuestions(signal?: AbortSignal): Promise<Question[]> {
  const res = await call(() => getQuestions({ signal }))
  return (res.data as { questions: Question[] | null }).questions ?? []
}

export async function fetchReturned(signal?: AbortSignal): Promise<Returned[]> {
  const res = await call(() => getReturned({ signal }))
  return (res.data as { returned: Returned[] | null }).returned ?? []
}

export async function fetchCleanup(signal?: AbortSignal): Promise<Leftover[]> {
  const res = await call(() => getCleanup({ signal }))
  return (res.data as { cleanup: Leftover[] | null }).cleanup ?? []
}

export type ScheduledFailure = Failure

export async function fetchScheduledFailures(signal?: AbortSignal): Promise<ScheduledFailure[]> {
  const res = await call(() => getScheduledFailures({ signal }))
  return (res.data as { failures: ScheduledFailure[] | null }).failures ?? []
}

// Marks the failures of one job seen through `through` (its ended_at) and returns the new list.
// The browser sets the Origin header the server checks; never set it here.
export async function markScheduledSeen(f: ScheduledSeenRequest): Promise<ScheduledFailure[]> {
  const res = await call(() => postScheduledSeen(f))
  return (res.data as { failures: ScheduledFailure[] | null }).failures ?? []
}

export type BrakeFault = Fault

export async function fetchBrakeFaults(signal?: AbortSignal): Promise<BrakeFault[]> {
  const res = await call(() => getBrakeFaults({ signal }))
  return (res.data as { faults: BrakeFault[] | null }).faults ?? []
}

// Marks one fault period seen and returns the new list. The browser sets the Origin header the
// server checks; never set it here.
export async function markBrakeFaultSeen(r: BrakeSeenRequest): Promise<BrakeFault[]> {
  const res = await call(() => postBrakeSeen(r))
  return (res.data as { faults: BrakeFault[] | null }).faults ?? []
}

export interface RunsData {
  runs: RunView[]
  deferred: DeferredView[]
  waiting: WaitingView[]
  workspaceUrl: string
  night: string
}

export async function fetchRuns(signal?: AbortSignal): Promise<RunsData> {
  const res = await call(() => getRuns({ signal }))
  const body = res.data as {
    runs: RunView[] | null
    deferred: DeferredView[] | null
    waiting?: WaitingView[] | null
    workspace_url?: string
    night?: string
  }
  return {
    runs: body.runs ?? [],
    deferred: body.deferred ?? [],
    waiting: (body.waiting ?? []).map((w) => ({ ...w, numbers: w.numbers ?? [] })),
    workspaceUrl: body.workspace_url ?? '',
    night: body.night ?? '',
  }
}

export async function fetchUsage(signal?: AbortSignal): Promise<Report> {
  const res = await call(() => getUsage({ signal }))
  return res.data as Report
}

// An older server answers without the ui_* fields.
export type Health = Pick<HealthOutputBody, 'version'> & Partial<Pick<HealthOutputBody, 'ui_commit' | 'ui_status'>>

export async function fetchHealth(signal?: AbortSignal): Promise<Health> {
  const res = await call(() => getHealth({ signal }))
  return res.data as Health
}

export interface PriorityRepo {
  slug: string
  // The issue search of the forge with a {q} placeholder; '' without a link.
  search_url: string
  issues: Issue[]
  milestones: Milestone[]
}

export interface PrioritiesData {
  repos: PriorityRepo[]
  runs: Run[]
  // The issues the controller parked because they wait on others; never null.
  waiting: Waiting[]
  sources: SourceStatus[]
}

export type { Finding, Unchecked }

// An inbox item with `blocked_by` and `options` (and each sub-question in it) always an array.
export type InboxItem = Omit<GeneratedInboxItem, 'blocked_by' | 'options'> & { blocked_by: Blocker[]; options: string[][] }

export interface InboxData {
  needs_action: InboxItem[]
  needs_session: InboxItem[]
  // How many issues a blockade keeps off each stack, after the filter; 0 from an older server.
  needs_action_blocked: number
  needs_session_blocked: number
  // The issues a rule of the controller flags as contradicting themselves; never null.
  contradictions: Finding[]
  // What a rule could not check; never null.
  contradictions_unchecked: Unchecked[]
  sources: SourceStatus[]
  // The role of the token serve writes with; absent (an older server) means answering is off.
  answer_role?: InboxRole
  // The filter this answer was read with: the server is the only one that applies it.
  filter: InboxFilter
  // The repos this answer was read without: the blocked counts cover the other repos only.
  hidden: string[]
}

function inboxItems(items: GeneratedInboxItem[] | null | undefined): InboxItem[] {
  return (items ?? []).map((i) => ({ ...i, blocked_by: i.blocked_by ?? [], options: (i.options ?? []).map((o) => o ?? []) }))
}

// The query of an Inbox read: a filter on `all` and no hidden repo are left out.
function inboxParams(hidden: string[], filter: InboxFilter): GetInboxParams | undefined {
  const params: GetInboxParams = {}
  if (hidden.length > 0) params.hidden = hidden.join(',')
  if (filter.milestone !== ALL) params.milestone = filter.milestone
  if (filter.priority !== ALL) params.priority = filter.priority
  return Object.keys(params).length === 0 ? undefined : params
}

// `hidden` are the repos not to read; none = every repo. The server applies `filter`, also to the counts.
export async function fetchInbox(hidden: string[], filter: InboxFilter = NO_FILTER, signal?: AbortSignal): Promise<InboxData> {
  const res = await call(() => getInbox(inboxParams(hidden, filter), { signal }))
  const body = res.data as InboxBody
  return {
    needs_action: inboxItems(body.needs_action),
    needs_session: inboxItems(body.needs_session),
    needs_action_blocked: body.needs_action_blocked ?? 0,
    needs_session_blocked: body.needs_session_blocked ?? 0,
    contradictions: body.contradictions ?? [],
    contradictions_unchecked: body.contradictions_unchecked ?? [],
    sources: body.sources ?? [],
    answer_role: body.answer_role,
    filter,
    hidden,
  }
}

// Posts an answer to an open question; a refusal comes back as ApiError(422) with its reason. The
// browser sets the Origin header the server checks; never set it here.
export async function answerInbox(req: InboxAnswerRequest): Promise<void> {
  await call(() => postInboxAnswer(req))
}

// Reports a needs_action, or an open `need: do` question, done; a refusal is ApiError(422).
export async function doneInbox(req: InboxDoneRequest): Promise<void> {
  await call(() => postInboxDone(req))
}

// `hidden` are the repos not to read; none = every repo.
export async function fetchPriorities(hidden: string[], signal?: AbortSignal): Promise<PrioritiesData> {
  const res = await call(() => getPriorities(hidden.length === 0 ? undefined : { hidden: hidden.join(',') }, { signal }))
  const body = res.data as { repos: Repo[] | null; runs: Run[] | null; waiting?: Waiting[] | null; sources?: SourceStatus[] | null }
  return {
    repos: (body.repos ?? []).map((r) => ({
      slug: r.slug,
      search_url: r.search_url ?? '',
      issues: (r.issues ?? []).map((i) => ({ ...i, blocked_by: i.blocked_by ?? [], label_names: i.label_names ?? [] })),
      milestones: r.milestones ?? [],
    })),
    runs: body.runs ?? [],
    waiting: (body.waiting ?? []).map((w) => ({ ...w, numbers: w.numbers ?? [] })),
    sources: body.sources ?? [],
  }
}

// Writes the ranks of milestones in one repo. A stale `from` comes back as ApiError(409). The
// browser sets the Origin header the server checks; never set it here.
export async function saveMilestoneRanks(repo: string, changes: RankChange[]): Promise<void> {
  await call(() => postMilestoneRanks({ repo, changes }))
}

export async function fetchLevelRepos(signal?: AbortSignal): Promise<LevelRepo[]> {
  const res = await call(() => getLevelRepos({ signal }))
  return (res.data as LevelReposOutputBody).repos ?? []
}

export async function fetchDirection(repo: string, signal?: AbortSignal): Promise<DirectionOutputBody> {
  const res = await call(() => getDirection({ repo }, { signal }))
  return res.data as DirectionOutputBody
}

export async function fetchSteer(repo: string, signal?: AbortSignal): Promise<SteerOutputBody> {
  const res = await call(() => getSteer({ repo }, { signal }))
  return res.data as SteerOutputBody
}

export async function fetchSettings(repo: string, signal?: AbortSignal): Promise<Settings> {
  const res = await call(() => getSettings({ repo }, { signal }))
  return res.data as Settings
}

// Sets one key in one layer (value null unsets it) and answers with the settings after it. The
// browser sets the Origin header the server checks; never set it here.
export async function saveSetting(req: SettingRequest): Promise<Settings> {
  const res = await call(() => postSettings(req))
  return res.data as Settings
}

export async function makeSettingsPR(repo: string): Promise<PRInfo> {
  const res = await call(() => postSettingsPr({ repo }))
  return res.data as PRInfo
}

export async function discardSettings(repo: string): Promise<void> {
  await call(() => postSettingsDiscard({ repo }))
}

// The next step of an error (UI-16): what the reader does after the cause.
export const RELOAD = ' — reload the page to retry'
export const SERVER_DOWN_STEP = ' — start `lighthouse serve` again, then reload the page'
export const SERVER_DOWN = `Server unreachable${SERVER_DOWN_STEP}`

export function forgeErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 503) return 'Forge not configured — set GH_TOKEN, and --repo or [dispatch] repos in host.toml'
    return `Forge unreachable: ${err.detail === '' ? `HTTP ${err.status}` : err.detail}${RELOAD}`
  }
  return SERVER_DOWN
}

export type TelemetryFilter = {
  repo?: string
  route?: string
  size?: string
  pr_size?: string
  area?: string
  model?: string
  harness?: string
  component?: string
}

// Drops empty values so an unset filter never reaches the query string.
function clean<K extends keyof TelemetryFilter>(filter: TelemetryFilter, keys: readonly K[]): Partial<Record<K, string>> {
  const out: Partial<Record<K, string>> = {}
  for (const k of keys) {
    const v = filter[k]
    if (v !== undefined && v !== '') out[k] = v
  }
  return out
}

const COMPONENT_KEYS = ['repo', 'route', 'size', 'pr_size', 'area', 'model', 'harness'] as const
const TRAJECTORY_KEYS = [...COMPONENT_KEYS, 'component'] as const

export async function fetchTelemetryComponents(filter: TelemetryFilter, signal?: AbortSignal): Promise<ComponentsReport> {
  const res = await call(() => getTelemetryComponents(clean(filter, COMPONENT_KEYS), { signal }))
  const body = res.data as ComponentsReport
  return { ...body, blocks: body.blocks ?? [] }
}

export async function fetchTelemetryTimeline(filter: TelemetryFilter, signal?: AbortSignal): Promise<TimelineReport> {
  const res = await call(() => getTelemetryTimeline(clean(filter, ['repo'] as const), { signal }))
  const body = res.data as TimelineReport
  return { markers: body.markers ?? [], weeks: body.weeks ?? [], machines: body.machines ?? [] }
}

export async function fetchTelemetryTrajectories(filter: TelemetryFilter, signal?: AbortSignal): Promise<ListRow[]> {
  const res = await call(() => getTelemetryTrajectories(clean(filter, TRAJECTORY_KEYS), { signal }))
  return (res.data as { trajectories: ListRow[] | null }).trajectories ?? []
}

export async function fetchTelemetryTrajectory(id: number, signal?: AbortSignal): Promise<Detail> {
  const res = await call(() => getTelemetryTrajectory(id, { signal }))
  return res.data as Detail
}

export async function fetchTelemetryCoverage(filter: TelemetryFilter, signal?: AbortSignal): Promise<CoverageReport> {
  const res = await call(() => getTelemetryCoverage(clean(filter, ['repo'] as const), { signal }))
  const body = res.data as CoverageReport
  return { ...body, lines: body.lines ?? [] }
}
