import { Check } from 'lucide-react'
import { type JSX, type ReactNode, useId } from 'react'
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
  milestoneChips: MilestoneChip[]
  milestoneSelected: ReadonlySet<string>
  onToggleMilestone: (key: string) => void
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

const HEADING = 'text-2xs font-semibold uppercase tracking-wider text-muted-foreground'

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
// segment in an outlined track, a repo or milestone a filter chip with a check.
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

function chipClass(on: boolean): string {
  return on
    ? 'inline-flex min-h-6 items-center gap-1.5 rounded-md border border-transparent bg-surface-container-high px-2 py-0.5 text-xs font-medium text-on-surface pointer-coarse:min-h-11 pointer-coarse:min-w-11'
    : 'inline-flex min-h-6 items-center gap-1.5 rounded-md border border-outline px-2 py-0.5 text-xs font-medium text-on-surface-variant hover:bg-surface-container-low hover:text-on-surface pointer-coarse:min-h-11 pointer-coarse:min-w-11'
}

// A control group with its visible name; the name is also the accessible name of the group.
function Labeled({ label, children }: { label: string; children: (id: string) => ReactNode }): JSX.Element {
  const id = useId()
  return (
    <div className="flex flex-wrap items-center gap-2">
      <span id={id} className={HEADING}>
        {label}
      </span>
      {children(id)}
    </div>
  )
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

function Chip({ on, onClick, children }: { on: boolean; onClick: () => void; children: ReactNode }): JSX.Element {
  return (
    <button type="button" aria-pressed={on} className={chipClass(on)} onClick={onClick}>
      {on ? <Check aria-hidden className="size-3" /> : <span aria-hidden className="inline-block size-3" />}
      {children}
    </button>
  )
}

export function Toolbar({
  view,
  onView,
  counts,
  repos,
  selected,
  onToggleRepo,
  milestoneChips,
  milestoneSelected,
  onToggleMilestone,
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
        <Labeled label="Repos">
          {(id) => (
            <div role="group" aria-labelledby={id} className="flex flex-wrap gap-1.5">
              {repos.map((slug) => (
                <Chip key={slug} on={selected.has(slug)} onClick={() => onToggleRepo(slug)}>
                  {slug}
                </Chip>
              ))}
            </div>
          )}
        </Labeled>
      </div>
      {view === 'status' && (
        <Labeled label="Milestone filter">
          {(id) => (
            <div role="group" aria-labelledby={id} className="flex flex-wrap gap-1.5">
              {milestoneChips.map((c) => (
                <Chip key={c.key} on={milestoneSelected.has(c.key)} onClick={() => onToggleMilestone(c.key)}>
                  <i aria-hidden className="inline-block size-2.5 rounded-sm" style={{ background: c.color }} />
                  {c.label}
                </Chip>
              ))}
            </div>
          )}
        </Labeled>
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
