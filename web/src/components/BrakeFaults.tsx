import { CircleExclamationPoint } from 'lucide-react'
import type { JSX } from 'react'
import { ApiError, RELOAD, SERVER_DOWN, type BrakeFault } from '@/lib/api'
import { formatDuration } from '@/lib/duration'
import { useNow } from '@/lib/now'
import { useBrakeFaults, useMarkBrakeFaultSeen } from '@/lib/queries'
import { EmptyState } from './EmptyState'
import { Panel } from './Panel'
import { roleClass } from './role'

function faultsErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    return `Brake faults unavailable: ${err.detail === '' ? `HTTP ${err.status}` : err.detail}${RELOAD}`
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

function span(from: string, to: number): string {
  return formatDuration(to - Date.parse(from))
}

function FaultRow({
  f,
  now,
  onMark,
  pending,
}: {
  f: BrakeFault
  now: number
  onMark: (id: number) => void
  pending: boolean
}): JSX.Element {
  const recovered = f.ended_at !== ''
  const markable = recovered || f.stale
  const name = f.node_name === '' ? f.brake : `${f.brake} on ${f.node_name}`
  return (
    <li className={`space-y-1 break-words ${recovered ? 'text-muted-foreground' : 'text-destructive font-medium'}`}>
      <p>
        {recovered ? (
          <span className={`mr-2 rounded-full px-2 py-0.5 text-xs font-medium ${roleClass('done')}`}>Recovered</span>
        ) : (
          <span className={`mr-2 rounded-full px-2 py-0.5 text-xs font-medium ${roleClass('error')}`}>Brake closed</span>
        )}
        {recovered
          ? `${f.brake} recovered at ${f.ended_at} after ${span(f.started_at, Date.parse(f.ended_at))}`
          : `${name} closed since ${f.started_at} (${span(f.started_at, now)})`}
      </p>
      <p>{f.reason}</p>
      {!recovered && <p>{`last checked ${f.checked_at}`}</p>}
      {!recovered && f.stale && <p>tick stalled</p>}
      {markable && (
        <button type="button" className={BUTTON} disabled={pending} onClick={() => onMark(f.id)}>
          Mark seen
        </button>
      )}
    </li>
  )
}

// Like ScheduledFailures, nothing renders while loading or when empty: a brake fault is a notice.
// With alwaysShow (the Machine strip, where the reader opened it) the panel shows its loading and
// empty states instead.
export function BrakeFaults({ alwaysShow = false }: { alwaysShow?: boolean }): JSX.Element | null {
  const { data, error, isPending } = useBrakeFaults()
  const mark = useMarkBrakeFaultSeen()
  const now = useNow()
  if (!alwaysShow && !error && (data === undefined || data.length === 0)) return null
  return (
    <Panel
      id="brake-faults"
      title="Brake faults"
      icon={CircleExclamationPoint}
      count={data?.length}
      // Only a closed brake is an error; recovered faults that wait to be marked seen ask for nothing.
      role={data?.some((f) => f.ended_at === '') ? 'error' : 'neutral'}
      error={error}
      errorText={faultsErrorText}
      loading={alwaysShow && isPending && !error}
    >
      {mark.error && <p role="alert">{markErrorText(mark.error)}</p>}
      {data && data.length === 0 && (
        <EmptyState what="No brake faults." next="A brake that closes appears here, and stays until it recovers and is marked seen." />
      )}
      {data && data.length > 0 && (
        <ul className="space-y-4">
          {data.map((f) => (
            <FaultRow key={f.id} f={f} now={now} pending={mark.isPending} onMark={(id) => mark.mutate({ id })} />
          ))}
        </ul>
      )}
    </Panel>
  )
}
