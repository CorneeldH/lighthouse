import { keepPreviousData, QueryClient, useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useRef, useState } from 'react'
import {
  ApiError,
  RELOAD,
  SERVER_DOWN_STEP,
  type BrakeFault,
  fetchBrakeFaults,
  fetchCleanup,
  markBrakeFaultSeen,
  fetchScheduledFailures,
  markScheduledSeen,
  type ScheduledFailure,
  fetchPriorities,
  fetchDirection,
  fetchTelemetryComponents,
  fetchTelemetryCoverage,
  fetchTelemetryTimeline,
  fetchTelemetryTrajectories,
  fetchTelemetryTrajectory,
  type TelemetryFilter,
  fetchInbox,
  answerInbox,
  doneInbox,
  fetchQuestions,
  fetchReturned,
  fetchRuns,
  fetchUsage,
  fetchHealth,
  fetchLevelRepos,
  fetchSteer,
  fetchSettings,
  saveSetting,
  makeSettingsPR,
  discardSettings,
  type PrioritiesData,
  saveMilestoneRanks,
} from './api'
import type { InboxAnswerRequest, InboxDoneRequest, SettingRequest, Settings, SourceStatus } from '@/api/lighthouse'
import { sourcePollInterval } from './sourcePoll'
import { NO_FILTER, type InboxFilter } from './inboxFilter'
import type { RankChange } from './priorities/moves'
import { setRank } from './priorities/rank'

export const USAGE_INTERVAL_MS = 30_000
export const FORGE_INTERVAL_MS = 300_000
export const QUESTIONS_INTERVAL_MS = 15_000

export const queryKeys = {
  inbox: ['inbox'],
  questions: ['questions'],
  returned: ['returned'],
  cleanup: ['cleanup'],
  scheduledFailures: ['scheduled-failures'],
  brakeFaults: ['brake-faults'],
  runs: ['runs'],
  priorities: ['priorities'],
  telemetry: (part: string, arg?: unknown) => ['telemetry', part, arg] as const,
  levelRepos: ['levels', 'repos'],
  direction: (repo: string) => ['direction', repo] as const,
  steer: (repo: string) => ['steer', repo] as const,
  settings: (repo: string) => ['settings', repo] as const,
  usage: ['usage'],
  health: ['health'],
} as const

// The repos an Inbox or Priorities read asks for: every repo the server reports except the hidden ones.
function requestedRepos(sources: readonly SourceStatus[] | undefined, hidden: readonly string[]): Set<string> {
  return new Set((sources ?? []).map((s) => s.slug).filter((slug) => !hidden.includes(slug)))
}

// The filters are in the key: a filter change is another read, never the cached unfiltered answer.
export function useInbox(hidden: string[], filter: InboxFilter = NO_FILTER) {
  return useQuery({
    queryKey: [...queryKeys.inbox, hidden, filter.milestone, filter.priority],
    queryFn: ({ signal }) => fetchInbox(hidden, filter, signal),
    refetchInterval: (q) => sourcePollInterval(q.state.data?.sources ?? [], requestedRepos(q.state.data?.sources, hidden), QUESTIONS_INTERVAL_MS),
    staleTime: QUESTIONS_INTERVAL_MS,
    placeholderData: keepPreviousData,
  })
}

// One write from the Inbox: an answer to an open question, or a needs_action reported done.
export type InboxAction = { kind: 'answer'; req: InboxAnswerRequest } | { kind: 'done'; req: InboxDoneRequest }

const sendInboxAction = (a: InboxAction) => (a.kind === 'answer' ? answerInbox(a.req) : doneInbox(a.req))

// Sends one Inbox write at a time per caller. `busy` takes the call synchronously, so a double
// click in the same tick sends once; it stays taken until the refetch of the inbox after a
// landed write is done, so the item never shows its buttons enabled between the two.
export function useInboxAction() {
  const client = useQueryClient()
  const busy = useRef(false)
  const { mutate, isPending, error } = useMutation({
    mutationFn: sendInboxAction,
    onSuccess: () => client.invalidateQueries({ queryKey: queryKeys.inbox }),
    onSettled: () => {
      busy.current = false
    },
  })
  const send = useCallback(
    (a: InboxAction) => {
      if (busy.current) return
      busy.current = true
      mutate(a)
    },
    [mutate],
  )
  return { send, pending: isPending, error }
}

export function useQuestions() {
  return useQuery({
    queryKey: queryKeys.questions,
    queryFn: ({ signal }) => fetchQuestions(signal),
    refetchInterval: QUESTIONS_INTERVAL_MS,
    staleTime: QUESTIONS_INTERVAL_MS,
  })
}

export function useReturned() {
  return useQuery({
    queryKey: queryKeys.returned,
    queryFn: ({ signal }) => fetchReturned(signal),
    refetchInterval: QUESTIONS_INTERVAL_MS,
    staleTime: QUESTIONS_INTERVAL_MS,
  })
}

export function useCleanup() {
  return useQuery({
    queryKey: queryKeys.cleanup,
    queryFn: ({ signal }) => fetchCleanup(signal),
    refetchInterval: FORGE_INTERVAL_MS,
    staleTime: FORGE_INTERVAL_MS,
  })
}

export function useScheduledFailures() {
  return useQuery({
    queryKey: queryKeys.scheduledFailures,
    queryFn: ({ signal }) => fetchScheduledFailures(signal),
    refetchInterval: FORGE_INTERVAL_MS,
    staleTime: FORGE_INTERVAL_MS,
  })
}

// The server answers a mark with the new list, so it goes straight into the cache.
export function useMarkScheduledSeen() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: markScheduledSeen,
    onSuccess: (failures: ScheduledFailure[]) => {
      client.setQueryData(queryKeys.scheduledFailures, failures)
    },
  })
}

export function useBrakeFaults() {
  return useQuery({
    queryKey: queryKeys.brakeFaults,
    queryFn: ({ signal }) => fetchBrakeFaults(signal),
    refetchInterval: USAGE_INTERVAL_MS,
    staleTime: USAGE_INTERVAL_MS,
  })
}

// The server answers a mark with the new list, so it goes straight into the cache.
export function useMarkBrakeFaultSeen() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: markBrakeFaultSeen,
    onSuccess: (faults: BrakeFault[]) => {
      client.setQueryData(queryKeys.brakeFaults, faults)
    },
  })
}

// Every repo except the hidden ones; the choice is part of the key, so a change is a new read while the
// repos already shown stay on screen.
export function usePriorities(hidden: string[]) {
  return useQuery({
    queryKey: [...queryKeys.priorities, hidden],
    queryFn: ({ signal }) => fetchPriorities(hidden, signal),
    refetchInterval: (q) => {
      const sources = q.state.data?.sources ?? []
      return sourcePollInterval(sources, requestedRepos(sources, hidden), FORGE_INTERVAL_MS)
    },
    staleTime: FORGE_INTERVAL_MS,
    placeholderData: keepPreviousData,
  })
}

export function useTelemetryComponents(filter: TelemetryFilter) {
  return useQuery({
    queryKey: queryKeys.telemetry('components', filter),
    queryFn: ({ signal }) => fetchTelemetryComponents(filter, signal),
    refetchInterval: FORGE_INTERVAL_MS,
    staleTime: FORGE_INTERVAL_MS,
    placeholderData: keepPreviousData,
  })
}

export function useTelemetryTimeline(filter: TelemetryFilter) {
  return useQuery({
    queryKey: queryKeys.telemetry('timeline', filter),
    queryFn: ({ signal }) => fetchTelemetryTimeline(filter, signal),
    refetchInterval: FORGE_INTERVAL_MS,
    staleTime: FORGE_INTERVAL_MS,
    placeholderData: keepPreviousData,
  })
}

export function useTelemetryTrajectories(filter: TelemetryFilter) {
  return useQuery({
    queryKey: queryKeys.telemetry('trajectories', filter),
    queryFn: ({ signal }) => fetchTelemetryTrajectories(filter, signal),
    refetchInterval: FORGE_INTERVAL_MS,
    staleTime: FORGE_INTERVAL_MS,
    placeholderData: keepPreviousData,
  })
}

export function useTelemetryTrajectory(id: number) {
  return useQuery({
    queryKey: queryKeys.telemetry('trajectory', id),
    queryFn: ({ signal }) => fetchTelemetryTrajectory(id, signal),
    refetchInterval: FORGE_INTERVAL_MS,
    staleTime: FORGE_INTERVAL_MS,
  })
}

export function useTelemetryCoverage(filter: TelemetryFilter) {
  return useQuery({
    queryKey: queryKeys.telemetry('coverage', filter),
    queryFn: ({ signal }) => fetchTelemetryCoverage(filter, signal),
    refetchInterval: FORGE_INTERVAL_MS,
    staleTime: FORGE_INTERVAL_MS,
    placeholderData: keepPreviousData,
  })
}

export const RANK_CONFLICT_TEXT = 'The order was just changed elsewhere; the list has been refreshed.'

const milestoneRanksKey = ['milestone-ranks'] as const

export interface RankVars {
  repo: string
  changes: RankChange[]
}

// Returns the priorities with the rank changes of one repo written into the descriptions.
function withRanks(data: PrioritiesData, { repo, changes }: RankVars): PrioritiesData {
  const to = new Map(changes.map((c) => [c.number, c.to]))
  return {
    ...data,
    repos: data.repos.map((r) =>
      r.slug !== repo
        ? r
        : {
            ...r,
            milestones: r.milestones.map((m) => {
              const rank = to.get(m.number)
              return rank === undefined ? m : { ...m, description: setRank(m.description, rank) }
            }),
          },
    ),
  }
}

// The milestones of the written repo before the optimistic edit, for the rollback on error.
interface RankSnapshot {
  milestones: PrioritiesData['repos'][number]['milestones'] | undefined
}

function rankErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 409) return RANK_CONFLICT_TEXT
    return `Save failed: ${err.detail === '' ? `HTTP ${err.status}` : err.detail}${RELOAD}`
  }
  return `Save failed: server unreachable${SERVER_DOWN_STEP}`
}

// Writes milestone ranks optimistically. The pending repos are tracked here, not through
// useMutation().isPending/variables, which only describe the latest call; two repos may be in
// flight at once. A repo enters the set synchronously in mutate, so a second click in the same
// tick is ignored, and leaves it only once its write and the refetch after it have landed.
// A failed write rolls back its own repo at once from the snapshot; the list is refetched once
// the last write has settled, so a refetch for one repo never wipes the optimistic ranks of
// another that is still in flight. A poll that lands in between can still show the old ranks
// of an in-flight repo for a moment, until the refetch after its write.
export function useMilestoneRanks() {
  const client = useQueryClient()
  const pendingRef = useRef(new Set<string>())
  const [pending, setPending] = useState<ReadonlySet<string>>(() => new Set())
  const [error, setError] = useState<string | null>(null)

  const release = useCallback((repo: string) => {
    pendingRef.current.delete(repo)
    setPending(new Set(pendingRef.current))
  }, [])

  const { mutate: run } = useMutation({
    mutationKey: milestoneRanksKey,
    mutationFn: ({ repo, changes }: RankVars) => saveMilestoneRanks(repo, changes),
    onMutate: async (vars): Promise<RankSnapshot> => {
      setError(null)
      await client.cancelQueries({ queryKey: queryKeys.priorities })
      // Every read of the priorities (one per repo choice) holds the milestone, so all of them change.
      const entries = client.getQueriesData<PrioritiesData>({ queryKey: queryKeys.priorities })
      const milestones = entries
        .map(([, d]) => d?.repos.find((r) => r.slug === vars.repo)?.milestones)
        .find((m) => m !== undefined)
      client.setQueriesData<PrioritiesData>({ queryKey: queryKeys.priorities }, (old) =>
        old === undefined ? old : withRanks(old, vars),
      )
      return { milestones }
    },
    onError: (err, vars, snapshot) => {
      setError(rankErrorText(err))
      const milestones = snapshot?.milestones
      if (milestones === undefined) return
      client.setQueriesData<PrioritiesData>({ queryKey: queryKeys.priorities }, (old) =>
        old === undefined
          ? old
          : { ...old, repos: old.repos.map((r) => (r.slug === vars.repo ? { ...r, milestones } : r)) },
      )
    },
    onSettled: async (_data, _err, vars) => {
      try {
        // This mutation still counts as running here. When repo A fails while repo B is still
        // in flight, A is rolled back and released without a refetch, so a quick second click
        // on A may plan from stale ranks and get a 409; the refetch after that heals it.
        if (client.isMutating({ mutationKey: milestoneRanksKey }) === 1) {
          await client.invalidateQueries({ queryKey: queryKeys.priorities })
        }
      } finally {
        release(vars.repo)
      }
    },
  })

  const mutate = useCallback(
    (vars: RankVars) => {
      if (pendingRef.current.has(vars.repo)) return
      pendingRef.current.add(vars.repo)
      setPending(new Set(pendingRef.current))
      run(vars)
    },
    [run],
  )
  const isPending = useCallback((repo: string) => pending.has(repo), [pending])
  return { mutate, isPending, error }
}

// The runs come from the tick state in the local database: no forge cost, so the usage interval.
export function useRuns() {
  return useQuery({
    queryKey: queryKeys.runs,
    queryFn: ({ signal }) => fetchRuns(signal),
    refetchInterval: USAGE_INTERVAL_MS,
    staleTime: USAGE_INTERVAL_MS,
  })
}

export function useUsage() {
  return useQuery({
    queryKey: queryKeys.usage,
    queryFn: ({ signal }) => fetchUsage(signal),
    refetchInterval: USAGE_INTERVAL_MS,
    staleTime: USAGE_INTERVAL_MS,
  })
}

export function useVersion() {
  return useQuery({
    queryKey: queryKeys.health,
    queryFn: ({ signal }) => fetchHealth(signal),
    select: (h) => h.version,
  })
}

export function useUiStatus() {
  return useQuery({
    queryKey: queryKeys.health,
    queryFn: ({ signal }) => fetchHealth(signal),
    select: (h) => ({ commit: h.ui_commit ?? '', status: h.ui_status ?? '' }),
  })
}

// retry is off: the interval is the retry, and a retry delays the error message.
export function newQueryClient(): QueryClient {
  return new QueryClient({ defaultOptions: { queries: { retry: false } } })
}

export function useLevelRepos() {
  return useQuery({
    queryKey: queryKeys.levelRepos,
    queryFn: ({ signal }) => fetchLevelRepos(signal),
    refetchInterval: FORGE_INTERVAL_MS,
    staleTime: FORGE_INTERVAL_MS,
  })
}

export function useDirection(repo: string) {
  return useQuery({
    queryKey: queryKeys.direction(repo),
    queryFn: ({ signal }) => fetchDirection(repo, signal),
    enabled: repo !== '',
    refetchInterval: USAGE_INTERVAL_MS,
    staleTime: USAGE_INTERVAL_MS,
  })
}

export function useSteer(repo: string) {
  return useQuery({
    queryKey: queryKeys.steer(repo),
    queryFn: ({ signal }) => fetchSteer(repo, signal),
    enabled: repo !== '',
    refetchInterval: USAGE_INTERVAL_MS,
    staleTime: USAGE_INTERVAL_MS,
  })
}

// The settings of one repo. serve answers from its status cache, so the usage interval is cheap;
// the bar on every tab reads the same queries and adds no poller of its own.
function settingsQuery(repo: string) {
  return {
    queryKey: queryKeys.settings(repo),
    queryFn: ({ signal }: { signal: AbortSignal }) => fetchSettings(repo, signal),
    enabled: repo !== '',
    refetchInterval: USAGE_INTERVAL_MS,
    staleTime: USAGE_INTERVAL_MS,
  }
}

export function useSettings(repo: string) {
  return useQuery(settingsQuery(repo))
}

// The settings of every repo in the list, for the bar on every tab.
export function useAllSettings(repos: string[]) {
  return useQueries({ queries: repos.map(settingsQuery) })
}

// The server answers a set with the settings after it, so they go straight into the cache.
export function useSaveSetting() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (req: SettingRequest) => saveSetting(req),
    onSuccess: (s: Settings, req) => {
      client.setQueryData(queryKeys.settings(req.repo), s)
    },
  })
}

// Opening the PR or discarding the round changes the branch state; the settings are fetched again.
export function useSettingsRound(repo: string) {
  const client = useQueryClient()
  const refetch = () => client.invalidateQueries({ queryKey: queryKeys.settings(repo) })
  const pr = useMutation({ mutationFn: () => makeSettingsPR(repo), onSuccess: refetch })
  const discard = useMutation({ mutationFn: () => discardSettings(repo), onSuccess: refetch })
  return { pr, discard }
}
