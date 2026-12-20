import type { JSX } from 'react'
import { HEADING, Labeled, MultiFilter } from '@/components/filter'
import { HUMAN_TURN_CLASS } from '@/components/linkClass'
import { roleClass } from '@/components/role'
import type { ViewId } from '@/lib/priorities/prefs'
import type { DepsOrder } from './layout'
import type { IssueStateName } from '@/lib/priorities/derive'
import { Block } from './Block'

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

interface LegendShape {
  key: string
  state: IssueStateName
  label: string
  blocked?: boolean
}

// Progress is the bar; Labels are the shapes the labels add on top of it (the cross is a blockade).
const PROGRESS: LegendShape[] = [
  { key: 'ready', state: 'ready', label: 'to do' },
  { key: 'active', state: 'active', label: 'active' },
  { key: 'done', state: 'done', label: 'done' },
]

const LABELS: LegendShape[] = [
  { key: 'needs_session', state: 'needs_session', label: 'needs session' },
  { key: 'blocked', state: 'ready', label: 'blocked', blocked: true },
  { key: 'needs_action', state: 'needs_action', label: 'needs action' },
]

const UNDERLINED: ReadonlySet<string> = new Set(['needs_session', 'needs_action'])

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
      <div className="flex flex-wrap items-center gap-x-6 gap-y-1 text-xs">
        <ShapeLegend heading="Progress" items={PROGRESS} />
        <ShapeLegend heading="Labels" items={LABELS} />
      </div>
    </div>
  )
}

function ShapeLegend({ heading, items }: { heading: string; items: LegendShape[] }): JSX.Element {
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
      <span className={HEADING}>{heading}</span>
      <ul aria-label={heading} className="flex flex-wrap items-center gap-x-4 gap-y-1">
        {items.map((it) => (
          <li key={it.key} data-testid="legend-state" className="inline-flex items-center gap-1.5">
            <Block
              testId="legend-block"
              state={it.state}
              blocked={it.blocked}
              color="var(--neutral-mark)"
              title={it.label}
              className="size-3.5"
            />
            <span
              data-underlined={UNDERLINED.has(it.key) ? 'true' : undefined}
              className={UNDERLINED.has(it.key) ? HUMAN_TURN_CLASS : undefined}
            >
              {it.label}
            </span>
          </li>
        ))}
      </ul>
    </div>
  )
}
