import { ChevronDown } from 'lucide-react'
import { useState, type ComponentType, type JSX } from 'react'
import type { Leftover } from '@/api/lighthouse'
import type { BrakeFault, RunsData, ScheduledFailure } from '@/lib/api'
import { splitDeferred } from '@/lib/deferred'
import { formatAgo } from '@/lib/format'
import { useNow } from '@/lib/now'
import { useBrakeFaults, useCleanup, useRuns, useScheduledFailures } from '@/lib/queries'
import { BrakeFaults } from '../BrakeFaults'
import { CleanupList } from '../CleanupList'
import { panelRole, roleClass, type Role } from '../role'
import { NightBlock, ParkedBlock, QueueBlock, RunningBlock, WaitingBlock } from '../RunBlocks'
import { ScheduledFailures } from '../ScheduledFailures'

interface Query<T> {
  data: T | undefined
  error: unknown
}

interface Queries {
  faults: Query<BrakeFault[]>
  runs: Query<RunsData>
  cleanup: Query<Leftover[]>
  failures: Query<ScheduledFailure[]>
}

interface Tally {
  // undefined while loading or failed: never shown as 0.
  count: number | undefined
  role: Role
}

// A counter over one query. A failed query is a dash in the error role, also when an older answer
// is still in the cache; a loading one a neutral dash. A known count takes its role from `role`,
// or else from panelRole by id and count.
function counter<T>(id: string, pick: (q: Queries) => Query<T>, count: (d: T) => number, role?: (d: T) => Role) {
  return (q: Queries): Tally => {
    const { data, error } = pick(q)
    if (error) return { count: undefined, role: 'error' }
    if (data === undefined) return { count: undefined, role: 'neutral' }
    const n = count(data)
    return { count: n, role: role ? role(data) : panelRole(id, n) }
  }
}

// The open block mounts once: a component defined at module level keeps its identity between
// renders of the strip, so a mark-seen alert or focus inside it survives a new count.
function BrakeFaultsBlock(): JSX.Element | null {
  return <BrakeFaults alwaysShow />
}

function ScheduledFailuresBlock(): JSX.Element | null {
  return <ScheduledFailures alwaysShow />
}

interface Item {
  id: string
  label: string
  tally: (q: Queries) => Tally
  Block: ComponentType
  // An item that exists only when it has rows: false hides the button and its block.
  present?: (q: Queries) => boolean
}

const ITEMS: Item[] = [
  {
    id: 'brake-faults',
    label: 'Brake faults',
    // Only a closed brake is an error, as in the panel itself.
    tally: counter('brake-faults', (q) => q.faults, (d) => d.length, (d) => (d.some((f) => f.ended_at === '') ? 'error' : 'neutral')),
    Block: BrakeFaultsBlock,
  },
  { id: 'running', label: 'Running', tally: counter('running', (q) => q.runs, (d) => d.runs.filter((r) => r.state === 'open').length), Block: RunningBlock },
  { id: 'parked', label: 'Parked', tally: counter('parked', (q) => q.runs, (d) => d.runs.filter((r) => r.state === 'parked').length), Block: ParkedBlock },
  { id: 'queue', label: 'Queue', tally: counter('queue', (q) => q.runs, (d) => splitDeferred(d.deferred).queue.length), Block: QueueBlock },
  {
    id: 'waiting',
    label: 'Waiting on issue',
    tally: counter('waiting', (q) => q.runs, (d) => d.waiting.length),
    Block: WaitingBlock,
    present: (q) => (q.runs.data?.waiting.length ?? 0) > 0,
  },
  { id: 'night', label: 'Night', tally: counter('night', (q) => q.runs, (d) => splitDeferred(d.deferred).night.length), Block: NightBlock },
  { id: 'cleanup', label: 'To clean up', tally: counter('cleanup', (q) => q.cleanup, (d) => d.length), Block: CleanupList },
  {
    id: 'scheduled-failures',
    label: 'Scheduled failures',
    tally: counter('scheduled-failures', (q) => q.failures, (d) => d.length),
    Block: ScheduledFailuresBlock,
  },
]

// The age of the newest dispatcher tick: the latest `at` over runs and deferred starts, 0 for none.
function newestTick(runs: { runs: { at: string }[]; deferred: { at: string }[] } | undefined): number {
  const ticks = [...(runs?.runs ?? []), ...(runs?.deferred ?? [])].map((r) => Date.parse(r.at)).filter((t) => !Number.isNaN(t))
  return ticks.length === 0 ? 0 : Math.max(...ticks)
}

function Count({ count, role }: { count: number | undefined; role: Role }): JSX.Element {
  return (
    <span data-count className={`min-w-8 rounded-full px-2 py-0.5 text-center text-xs font-semibold ${roleClass(role)}`}>
      {count ?? (
        <>
          <span aria-hidden="true">–</span>
          <span className="sr-only">unavailable</span>
        </>
      )}
    </span>
  )
}

// The automatic side of the machine above the stacks: one button per Controller block, each with
// its count. The reader opens one block at a time; nothing opens by itself.
export function MachineStrip(): JSX.Element {
  const faults = useBrakeFaults()
  const runs = useRuns()
  const cleanup = useCleanup()
  const failures = useScheduledFailures()
  const now = useNow()
  const [open, setOpen] = useState<string | null>(null)

  const queries: Queries = { faults, runs, cleanup, failures }
  const items = ITEMS.filter((it) => it.present?.(queries) ?? true)
  const tickAt = newestTick(runs.error ? undefined : runs.data)

  return (
    <section aria-labelledby="machine-heading" className="space-y-3">
      <div className="flex flex-wrap items-baseline gap-2 border-b border-outline-variant pb-1">
        <h3 id="machine-heading" className="text-base font-semibold text-on-surface">
          Machine
        </h3>
        {/* No aria-live: the age changes every minute and would be read out each time (UI-27). */}
        {tickAt > 0 && (
          <span className="text-sm text-on-surface-variant">
            <span aria-hidden="true">· </span>
            {`tick ${formatAgo(now, tickAt)}`}
          </span>
        )}
      </div>
      <div className="flex flex-wrap gap-2">
        {items.map((it) => {
          const { count, role } = it.tally(queries)
          const expanded = open === it.id
          // The name is the visible text, count first (WCAG 2.5.3).
          return (
            <button
              key={it.id}
              type="button"
              aria-expanded={expanded}
              aria-controls={`machine-${it.id}`}
              data-role={role}
              onClick={() => setOpen(expanded ? null : it.id)}
              className={`inline-flex min-h-6 items-center gap-2 rounded-full border px-3 py-1 text-sm pointer-coarse:min-h-11 ${
                expanded
                  ? 'border-outline bg-surface-container-high text-on-surface'
                  : 'border-outline-variant text-on-surface-variant hover:bg-surface-container hover:text-on-surface'
              }`}
            >
              <Count count={count} role={role} />
              <span>{it.label}</span>
              <ChevronDown aria-hidden className={`size-4 ${expanded ? 'rotate-180' : ''}`} />
            </button>
          )
        })}
      </div>
      {items.map((it) => (
        <div key={it.id} id={`machine-${it.id}`} hidden={open !== it.id}>
          {open === it.id && <it.Block />}
        </div>
      ))}
    </section>
  )
}
