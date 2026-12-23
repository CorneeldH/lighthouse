import type { JSX } from 'react'
import { Labeled, MultiFilter } from '@/components/filter'
import { HUMAN_TURN_CLASS } from '@/components/linkClass'
import { roleClass } from '@/components/role'
import type { ViewId } from '@/lib/priorities/prefs'
import type { DepsOrder } from './layout'
import { STATUS_ORDER, type IssueStateName } from '@/lib/priorities/derive'
import { STATE_LABEL } from '@/lib/priorities/stateLabel'
import { Block, Cross } from './Block'

// A filter chip of the Status view; its colour swatch is the legend of the milestone colours there.
export interface MilestoneChip {
  key: string
  label: string
  color: string
}

interface ToolbarProps {
  view: ViewId
  onView: (v: ViewId) => void
  counts: Record<ViewId, number>
  repos: string[]
  selected: Set<string>
  onToggleRepo: (slug: string) => void
  // Every option of a filter on (true) or off (false): Select all and Select none of its dropdown.
  onAllRepos: (on: boolean) => void
  milestoneChips: MilestoneChip[]
  milestoneSelected: ReadonlySet<string>
  onToggleMilestone: (key: string) => void
  onAllMilestones: (on: boolean) => void
  msOrder: 'computed' | 'priority'
  onMsOrder: (o: 'computed' | 'priority') => void
  depsOrder: DepsOrder
  onDepsOrder: (o: DepsOrder) => void
}

const UNDERLINED: ReadonlySet<IssueStateName> = new Set(['needs_session', 'needs_action'])

const VIEWS: Array<{ id: ViewId; label: string }> = [
  { id: 'deps', label: 'Dependencies' },
  { id: 'milestones', label: 'Milestones' },
  { id: 'backlog', label: 'Backlog' },
  { id: 'status', label: 'Status' },
]

// The computed order sorts on % done; its button shows only the sign, its name says it in full.
const ORDERS: Array<{ id: 'computed' | 'priority'; label: string; name: string }> = [
  { id: 'computed', label: '%', name: '% done' },
  { id: 'priority', label: 'Priority', name: 'Priority' },
]

const SORTS: Array<{ id: DepsOrder; label: string }> = [
  { id: 'prio', label: 'Prio-weight' },
  { id: 'weight', label: 'Weight' },
  { id: 'crossings', label: 'Fewest crossings' },
]

// Written out in full: Tailwind only generates classes it finds whole in the source (UI-11: hover,
// selected and focus-visible come from the global ring). Each group has its own look, so the
// reader sees three kinds of control: the view is a tab with an underline, the order a filled
// segment in an outlined track, a repo or milestone a filter (chips, or a dropdown past UI-31).
function viewClass(on: boolean): string {
  return on
    ? '-mb-px inline-flex min-h-9 items-center gap-2 border-b-2 border-primary px-3 text-sm font-semibold text-on-surface pointer-coarse:min-h-11'
    : '-mb-px inline-flex min-h-9 items-center gap-2 border-b-2 border-transparent px-3 text-sm font-medium text-on-surface-variant hover:border-outline hover:text-on-surface pointer-coarse:min-h-11'
}

function segmentClass(on: boolean): string {
  return on
    ? 'min-h-6 rounded-full bg-primary px-3 py-0.5 text-xs font-semibold text-on-primary pointer-coarse:min-h-11 pointer-coarse:min-w-11'
    : 'min-h-6 rounded-full px-3 py-0.5 text-xs font-medium text-on-surface-variant hover:bg-surface-container-high hover:text-on-surface pointer-coarse:min-h-11 pointer-coarse:min-w-11'
}

function Segments<T extends string>({
  label,
  options,
  value,
  onChange,
}: {
  label: string
  options: Array<{ id: T; label: string; name?: string }>
  value: T
  onChange: (v: T) => void
}): JSX.Element {
  return (
    <Labeled label={label}>
      {(id) => (
        <div role="group" aria-labelledby={id} className="inline-flex flex-wrap gap-0.5 rounded-full border border-outline p-0.5">
          {options.map((o) => {
            const on = o.id === value
            return (
              <button
                key={o.id}
                type="button"
                aria-pressed={on}
                aria-label={o.name}
                title={o.name}
                className={segmentClass(on)}
                onClick={() => onChange(o.id)}
              >
                {o.label}
              </button>
            )
          })}
        </div>
      )}
    </Labeled>
  )
}

export function Toolbar({
  view,
  onView,
  counts,
  repos,
  selected,
  onToggleRepo,
  onAllRepos,
  milestoneChips,
  milestoneSelected,
  onToggleMilestone,
  onAllMilestones,
  msOrder,
  onMsOrder,
  depsOrder,
  onDepsOrder,
}: ToolbarProps): JSX.Element {
  return (
    <div className="space-y-3">
      <div role="group" aria-label="View" className="flex flex-wrap gap-1 border-b border-outline-variant">
        {VIEWS.map((v) => {
          const on = v.id === view
          return (
            <button key={v.id} type="button" aria-pressed={on} className={viewClass(on)} onClick={() => onView(v.id)}>
              {v.label} <span className={`rounded-full ${roleClass('neutral')} px-1.5 text-xs font-medium`}>{counts[v.id]}</span>
            </button>
          )
        })}
      </div>
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
        {view === 'milestones' && <Segments label="Order" options={ORDERS} value={msOrder} onChange={onMsOrder} />}
        {view === 'deps' && <Segments label="Sort" options={SORTS} value={depsOrder} onChange={onDepsOrder} />}
        <MultiFilter
          label="Repos"
          options={repos.map((slug) => ({ key: slug, label: slug }))}
          selected={selected}
          onToggle={onToggleRepo}
          onSelectAll={() => onAllRepos(true)}
          onSelectNone={() => onAllRepos(false)}
        />
      </div>
      {view === 'status' && (
        <MultiFilter
          label="Milestone filter"
          options={milestoneChips.map((c) => ({ key: c.key, label: c.label, swatch: c.color }))}
          selected={milestoneSelected}
          onToggle={onToggleMilestone}
          onSelectAll={() => onAllMilestones(true)}
          onSelectNone={() => onAllMilestones(false)}
        />
      )}
      <ShapeLegend />
    </div>
  )
}

// The states in the order of the status board. Blocked can lie on every state, so it stands apart
// and its cross is drawn on an empty shape that is no state.
function ShapeLegend(): JSX.Element {
  return (
    <ul aria-label="Legend" className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs">
      {STATUS_ORDER.map((state) => (
        <li key={state} data-testid="legend-state" className="inline-flex items-center gap-1.5">
          <Block
            testId="legend-block"
            state={state}
            color="var(--neutral-mark)"
            title={STATE_LABEL[state]}
            className="size-3.5"
          />
          <span
            data-underlined={UNDERLINED.has(state) ? 'true' : undefined}
            className={UNDERLINED.has(state) ? HUMAN_TURN_CLASS : undefined}
          >
            {STATE_LABEL[state]}
          </span>
        </li>
      ))}
      <li className="inline-flex items-center gap-1.5 border-l border-outline pl-4">
        <i
          data-testid="legend-blocked"
          title="blocked"
          className="relative size-3.5 overflow-hidden rounded-sm border border-outline bg-surface"
        >
          <Cross />
        </i>
        <span>blocked</span>
      </li>
    </ul>
  )
}
