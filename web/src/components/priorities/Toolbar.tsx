import type { JSX } from 'react'
import { MilestoneTitle } from './MilestoneTitle'
import type { ViewId } from '@/lib/priorities/prefs'
import type { DepsOrder } from './layout'
import type { IssueStateName } from '@/lib/priorities/derive'
import { Block } from './Block'

export interface LegendItem {
  key: string
  label: string
  color: string
  url?: string
}

interface ToolbarProps {
  view: ViewId
  onView: (v: ViewId) => void
  counts: Record<ViewId, number>
  repos: string[]
  selected: Set<string>
  onToggleRepo: (slug: string) => void
  legend: LegendItem[]
  milestoneChips: LegendItem[]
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
// selected and focus-visible come from the global ring).
function segmentClass(on: boolean): string {
  return on
    ? 'min-h-6 rounded-full bg-primary px-3 py-1 text-sm font-medium text-on-primary pointer-coarse:min-h-11 pointer-coarse:min-w-11'
    : 'min-h-6 rounded-full bg-surface-container-high px-3 py-1 text-sm font-medium text-on-surface-variant hover:bg-surface-container hover:text-on-surface pointer-coarse:min-h-11 pointer-coarse:min-w-11'
}

function chipClass(on: boolean, extra: string): string {
  const base = 'min-h-6 rounded-full px-3 py-0.5 text-xs font-medium pointer-coarse:min-h-11 pointer-coarse:min-w-11'
  const tone = on
    ? 'bg-primary text-on-primary'
    : 'bg-surface-container-high text-on-surface-variant hover:bg-surface-container hover:text-on-surface'
  return extra === '' ? `${base} ${tone}` : `${extra} ${base} ${tone}`
}

export function Toolbar({
  view,
  onView,
  counts,
  repos,
  selected,
  onToggleRepo,
  legend,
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
      <div className="flex flex-wrap items-center gap-4">
        <div role="group" aria-label="View" className="inline-flex gap-1">
          {VIEWS.map((v) => {
            const on = v.id === view
            return (
              <button
                key={v.id}
                type="button"
                aria-pressed={on}
                className={segmentClass(on)}
                onClick={() => onView(v.id)}
              >
                {v.label} <span className="opacity-70">{counts[v.id]}</span>
              </button>
            )
          })}
        </div>
        {view === 'milestones' && (
          <div role="group" aria-label="Order" className="inline-flex gap-1">
            {ORDERS.map((o) => {
              const on = o.id === msOrder
              return (
                <button
                  key={o.id}
                  type="button"
                  aria-pressed={on}
                  aria-label={o.name}
                  title={o.name}
                  className={segmentClass(on)}
                  onClick={() => onMsOrder(o.id)}
                >
                  {o.label}
                </button>
              )
            })}
          </div>
        )}
        {view === 'deps' && (
          <div role="group" aria-label="Sort" className="inline-flex gap-1">
            {SORTS.map((o) => {
              const on = o.id === depsOrder
              return (
                <button
                  key={o.id}
                  type="button"
                  aria-pressed={on}
                  className={segmentClass(on)}
                  onClick={() => onDepsOrder(o.id)}
                >
                  {o.label}
                </button>
              )
            })}
          </div>
        )}
        <div role="group" aria-label="Repos" className="flex flex-wrap gap-2">
          {repos.map((slug) => {
            const on = selected.has(slug)
            return (
              <button
                key={slug}
                type="button"
                aria-pressed={on}
                className={chipClass(on, '')}
                onClick={() => onToggleRepo(slug)}
              >
                {slug}
              </button>
            )
          })}
        </div>
      </div>
      {view === 'status' && (
        <div role="group" aria-label="Milestone filter" className="flex flex-wrap gap-2">
          {milestoneChips.map((c) => {
            const on = milestoneSelected.has(c.key)
            return (
              <button
                key={c.key}
                type="button"
                aria-pressed={on}
                className={chipClass(on, 'inline-flex items-center gap-1.5')}
                onClick={() => onToggleMilestone(c.key)}
              >
                <i aria-hidden className="inline-block size-2.5 rounded-sm" style={{ background: c.color }} />
                {c.label}
              </button>
            )
          })}
        </div>
      )}
      <div className="flex flex-wrap items-center gap-x-6 gap-y-1 text-xs">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
          <span className={HEADING}>Milestones</span>
          <ul aria-label="Milestones" className="flex flex-wrap items-center gap-x-4 gap-y-1">
            {legend.map((l) => (
              <li key={l.key} className="inline-flex items-center gap-1.5">
                <i aria-hidden className="inline-block size-3 rounded-sm" style={{ background: l.color }} />
                <MilestoneTitle title={l.label} url={l.url} />
              </li>
            ))}
          </ul>
        </div>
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
              className={UNDERLINED.has(it.key) ? 'underline underline-offset-2 decoration-2' : undefined}
            >
              {it.label}
            </span>
          </li>
        ))}
      </ul>
    </div>
  )
}
