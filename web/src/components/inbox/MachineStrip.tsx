import { ChevronDown } from 'lucide-react'
import { useState, type JSX } from 'react'
import { splitDeferred } from '@/lib/deferred'
import { formatAgo } from '@/lib/format'
import { useNow } from '@/lib/now'
import { useBrakeFaults, useCleanup, useRuns, useScheduledFailures } from '@/lib/queries'
import { BrakeFaults } from '../BrakeFaults'
import { CleanupList } from '../CleanupList'
import { panelRole, roleClass, type Role } from '../role'
import { NightBlock, ParkedBlock, QueueBlock, RunningBlock } from '../RunBlocks'
import { ScheduledFailures } from '../ScheduledFailures'

interface Item {
  id: string
  label: string
  // undefined while loading or failed: never shown as 0.
  count: number | undefined
  failed: boolean
  // Overrides the meaning panelRole gives by id and count, for items that differ in weight.
  role?: Role
  block: () => JSX.Element | null
}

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

// The automatic side of the machine under the stacks: one button per Controller block, each with
// its count. The reader opens one block at a time; nothing opens by itself.
export function MachineStrip(): JSX.Element {
  const faults = useBrakeFaults()
  const runs = useRuns()
  const cleanup = useCleanup()
  const failures = useScheduledFailures()
  const now = useNow()
  const [open, setOpen] = useState<string | null>(null)

  // A failed query shows a dash even when an older answer is still in the cache.
  const known = <T,>(q: { data: T | undefined; error: unknown }): T | undefined => (q.error ? undefined : q.data)
  const runsData = known(runs)
  const split = runsData ? splitDeferred(runsData.deferred) : undefined
  const faultsData = known(faults)
  const failuresData = known(failures)
  const cleanupData = known(cleanup)

  const items: Item[] = [
    {
      id: 'brake-faults',
      label: 'Brake faults',
      count: faultsData?.length,
      failed: Boolean(faults.error),
      // Only a closed brake is an error, as in the panel itself.
      role: faultsData?.some((f) => f.ended_at === '') ? 'error' : 'neutral',
      block: () => <BrakeFaults alwaysShow />,
    },
    {
      id: 'running',
      label: 'Running',
      count: runsData?.runs.filter((r) => r.state === 'open').length,
      failed: Boolean(runs.error),
      block: RunningBlock,
    },
    {
      id: 'parked',
      label: 'Parked',
      count: runsData?.runs.filter((r) => r.state === 'parked').length,
      failed: Boolean(runs.error),
      block: ParkedBlock,
    },
    { id: 'queue', label: 'Queue', count: split?.queue.length, failed: Boolean(runs.error), block: QueueBlock },
    { id: 'night', label: 'Night', count: split?.night.length, failed: Boolean(runs.error), block: NightBlock },
    { id: 'cleanup', label: 'To clean up', count: cleanupData?.length, failed: Boolean(cleanup.error), block: CleanupList },
    {
      id: 'scheduled-failures',
      label: 'Scheduled failures',
      count: failuresData?.length,
      failed: Boolean(failures.error),
      block: () => <ScheduledFailures alwaysShow />,
    },
  ]

  const tickAt = newestTick(runsData)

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
          const role: Role = it.failed ? 'error' : (it.role ?? panelRole(it.id, it.count))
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
              <Count count={it.count} role={role} />
              <span>{it.label}</span>
              <ChevronDown aria-hidden className={`size-4 ${expanded ? 'rotate-180' : ''}`} />
            </button>
          )
        })}
      </div>
      {items.map((it) => (
        <div key={it.id} id={`machine-${it.id}`} hidden={open !== it.id}>
          {open === it.id && <it.block />}
        </div>
      ))}
    </section>
  )
}
