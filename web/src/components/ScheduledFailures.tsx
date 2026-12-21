import { CircleExclamationPoint } from 'lucide-react'
import type { JSX } from 'react'
import { ApiError, RELOAD, SERVER_DOWN } from '@/lib/api'
import { useMarkScheduledSeen, useScheduledFailures } from '@/lib/queries'
import { EmptyState } from './EmptyState'
import { Panel } from './Panel'
import { roleClass } from './role'
import { RunSubject } from './RunSubject'

function failuresErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    return `Failed scheduled runs unavailable: ${err.detail === '' ? `HTTP ${err.status}` : err.detail}${RELOAD}`
  }
  return SERVER_DOWN
}

function markErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    return `Mark seen failed: ${err.detail === '' ? `HTTP ${err.status}` : err.detail} — try again`
  }
  return 'Mark seen failed: server unreachable — try again'
}

const BUTTON =
  'rounded border border-border px-2 py-0.5 text-sm hover:bg-muted disabled:cursor-not-allowed disabled:opacity-40'

// Unlike CleanupList, the list renders nothing while loading or when empty: a failed scheduled
// run is a notice, and no failures means no block on the page. With alwaysShow (the Machine strip,
// where the reader opened it) the panel shows its loading and empty states instead.
export function ScheduledFailures({ alwaysShow = false }: { alwaysShow?: boolean }): JSX.Element | null {
  const { data, error, isPending } = useScheduledFailures()
  const mark = useMarkScheduledSeen()
  if (!alwaysShow && !error && (data === undefined || data.length === 0)) return null
  return (
    <Panel
      id="scheduled-failures"
      title="Failed scheduled runs"
      icon={CircleExclamationPoint}
      count={data?.length}
      error={error}
      errorText={failuresErrorText}
      loading={alwaysShow && isPending && !error}
    >
      {mark.error && <p role="alert">{markErrorText(mark.error)}</p>}
      {data && data.length === 0 && (
        <EmptyState what="No failed scheduled runs." next="A scheduled job that fails appears here until it is marked seen." />
      )}
      {data && data.length > 0 && (
        <ul className="space-y-4">
          {data.map((f) => (
            <li key={`${f.repo}/${f.schedule}`} className="space-y-1">
              <p>
                <span className={`mr-2 rounded-full px-2 py-0.5 text-xs font-medium ${roleClass('error')}`}>Failed</span>
                <RunSubject repo={f.repo} issue={0} schedule={f.schedule} />
              </p>
              <p>
                <code>{`slot ${f.slot}`}</code>
              </p>
              <p>{f.reason}</p>
              <p>{`${f.count}× since ${f.seen_at === '' ? 'start' : f.seen_at}`}</p>
              <button
                type="button"
                className={BUTTON}
                disabled={mark.isPending}
                onClick={() => mark.mutate({ repo: f.repo, schedule: f.schedule, through: f.ended_at })}
              >
                Mark seen
              </button>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  )
}
