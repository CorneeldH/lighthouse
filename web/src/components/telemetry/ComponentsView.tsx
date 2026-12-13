import type { JSX } from 'react'
import type { Block } from '@/api/lighthouse'
import { EmptyState } from '@/components/EmptyState'
import { forgeErrorText, type TelemetryFilter } from '@/lib/api'
import { useTelemetryComponents } from '@/lib/queries'
import { ComparisonBlock } from './ComparisonBlock'
import { FilterBar } from './FilterBar'

interface ComponentsViewProps {
  filter: TelemetryFilter
  onFilterChange: (filter: TelemetryFilter) => void
}

function Blocks({ blocks }: { blocks: Block[] }): JSX.Element {
  if (blocks.length === 0) return <EmptyState what="No comparisons yet" next="Comparisons appear here once trajectories are recorded." />
  return <>{blocks.map((b) => <ComparisonBlock key={b.name} block={b} />)}</>
}

export function ComponentsView({ filter, onFilterChange }: ComponentsViewProps): JSX.Element {
  const q = useTelemetryComponents(filter)
  return (
    <div className="space-y-3">
      {q.error !== null && q.error !== undefined && <p role="alert">{forgeErrorText(q.error)}</p>}
      {(q.isPending || q.isPlaceholderData) && <p>Loading…</p>}
      {q.data && <FilterBar options={q.data.options} value={filter} onChange={onFilterChange} />}
      {q.data && <Blocks blocks={q.data.blocks ?? []} />}
    </div>
  )
}
