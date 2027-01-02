import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getBacklogSuggestions, postBacklogJudge, type BacklogReport } from '@/api/lighthouse'
import { ApiError, SERVER_DOWN } from '@/lib/api'

// While a judgment runs; the reader waits for the result.
export const JUDGING_INTERVAL_MS = 2000
// Otherwise: slow, so a judgment that begins elsewhere (the job, the CLI) still shows up.
export const IDLE_INTERVAL_MS = 30_000

// The server has no planning in its cache yet (503): a state to wait out, not a failure.
type Read = { pending: true } | { pending: false; report: BacklogReport }

const key = (repo: string) => ['backlog-suggestions', repo] as const

async function read(repo: string, signal: AbortSignal): Promise<Read> {
  const res = await getBacklogSuggestions({ repo }, { signal })
  if (res.status === 200) return { pending: false, report: res.data }
  if (res.status === 503) return { pending: true }
  throw new ApiError(res.status, res.data.detail ?? '')
}

function errorText(err: unknown): string | null {
  if (err === null || err === undefined) return null
  if (err instanceof ApiError) return err.detail === '' ? `HTTP ${err.status}` : err.detail
  return SERVER_DOWN
}

export interface BacklogSuggestionsState {
  report: BacklogReport | null
  // The planning of the repo has not been read yet.
  pending: boolean
  loading: boolean
  running: boolean
  start: () => void
  // The failed read or the failed click, in words; null when there is none.
  error: string | null
}

// The judgment of one repo: its report, polled at JUDGING_INTERVAL_MS while it runs, and the click
// that starts it. A 409 on the click means it runs already, which is the state the button takes.
export function useBacklogSuggestions(repo: string): BacklogSuggestionsState {
  const client = useQueryClient()
  const query = useQuery({
    queryKey: key(repo),
    queryFn: ({ signal }) => read(repo, signal),
    refetchInterval: (q) => (q.state.data && !q.state.data.pending && q.state.data.report.running ? JUDGING_INTERVAL_MS : IDLE_INTERVAL_MS),
    staleTime: 0,
  })
  const markRunning = () => {
    client.setQueryData<Read>(key(repo), (old) => (old && !old.pending ? { pending: false, report: { ...old.report, running: true } } : old))
    void client.invalidateQueries({ queryKey: key(repo) })
  }
  const judge = useMutation({
    mutationFn: async () => {
      const res = await postBacklogJudge({ repo })
      if (res.status === 202 || res.status === 409) return
      throw new ApiError(res.status, res.data.detail ?? '')
    },
    onSuccess: markRunning,
  })
  const data = query.data
  const report = data && !data.pending ? data.report : null
  return {
    report,
    pending: data?.pending === true,
    loading: data === undefined && !query.isError,
    running: report?.running === true,
    start: () => judge.mutate(),
    error: errorText(judge.error ?? query.error),
  }
}
