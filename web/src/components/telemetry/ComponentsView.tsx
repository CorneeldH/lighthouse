import type { JSX } from 'react'
import type { Block, Validation } from '@/api/lighthouse'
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

// Whether the Recovered column is checked against hand labels, one line per repo. Only a kappa
// counts as validated: a partly labelled sample already has a date.
function ValidationLines({ entries }: { entries: Validation[] }): JSX.Element {
  const lines =
    entries.length === 0
      ? ['Recovered: niet gevalideerd']
      : entries.map((v) => `Recovered (${v.repo}): ${v.kappa === null ? 'niet gevalideerd' : `κ ${v.kappa.toFixed(2)}, ${v.date}`}`)
  return (
    <div className="text-sm break-words text-muted-foreground">
      {lines.map((line) => (
        <p key={line}>{line}</p>
      ))}
    </div>
  )
}

export function ComponentsView({ filter, onFilterChange }: ComponentsViewProps): JSX.Element {
  const q = useTelemetryComponents(filter)
  return (
    <div className="space-y-3">
      {q.error !== null && q.error !== undefined && <p role="alert">{forgeErrorText(q.error)}</p>}
      {(q.isPending || q.isPlaceholderData) && <p>Loading…</p>}
      {q.data && <FilterBar options={q.data.options} value={filter} onChange={onFilterChange} />}
      {q.data && <ValidationLines entries={q.data.validation ?? []} />}
      {q.data && <Blocks blocks={q.data.blocks ?? []} />}
    </div>
  )
}
