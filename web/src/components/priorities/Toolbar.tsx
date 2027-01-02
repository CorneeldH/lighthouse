import type { JSX, KeyboardEvent, ReactNode } from 'react'
import { Labeled, MultiFilter } from '@/components/filter'
import { roleClass } from '@/components/role'
import type { ViewId } from '@/lib/priorities/prefs'
import type { DepsOrder } from './layout'
import { STATUS_ORDER, type BlockOrder, type WaitKind } from '@/lib/priorities/derive'
import type { Highlight } from '@/lib/priorities/highlight'
import { STATE_LABEL } from '@/lib/priorities/stateLabel'
import { Block, Signs } from './Block'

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
  blockOrder: BlockOrder
  onBlockOrder: (o: BlockOrder) => void
  depsOrder: DepsOrder
  onDepsOrder: (o: DepsOrder) => void
  highlight: Highlight | null
  // A click on a shape of the legend.
  onHighlight: (h: Highlight) => void
  // An issue of the loaded repos lies with the controller: only then the legend has its item.
  hasController: boolean
  // The Waits filter of the Status view, which stands there in place of the legend.
  waitsSelected: ReadonlySet<WaitKind>
  onToggleWaits: (kind: WaitKind) => void
  onAllWaits: (on: boolean) => void
  // The search term as typed, a keystroke in the field, and an Escape in it: the Toolbar leaves the
  // Escape unhandled, so the caller decides whether it clears the term or goes on to the legend.
  search: string
  onSearch: (v: string) => void
  onSearchEscape: (e: KeyboardEvent) => void
}

const WAITS: Array<{ key: WaitKind; label: string }> = [
  { key: 'none', label: 'not waiting' },
  { key: 'issue', label: 'waits on issue' },
  { key: 'external', label: 'waits on external' },
  { key: 'dated', label: 'waits until date' },
]

const VIEWS: Array<{ id: ViewId; label: string }> = [
  { id: 'deps', label: 'Dependencies' },
  { id: 'milestones', label: 'Milestones' },
  { id: 'status', label: 'Status' },
]

// The computed order sorts on % done; its button shows only the sign, its name says it in full.
const ORDERS: Array<{ id: 'computed' | 'priority'; label: string; name: string }> = [
  { id: 'computed', label: '%', name: '% done' },
  { id: 'priority', label: 'Priority', name: 'Priority' },
]

// The order of the blocks within one row of Milestones.
const BLOCK_ORDERS: Array<{ id: BlockOrder; label: string }> = [
  { id: 'state', label: 'State' },
  { id: 'number', label: 'Number' },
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

// One line of text, as high as the other controls of the row, and 44 px on a coarse pointer (UI-13).
const SEARCH_FIELD =
  'min-h-6 w-44 rounded-md border border-outline bg-surface px-2 py-0.5 text-xs text-on-surface pointer-coarse:min-h-11'

// A free text field, so it is no MultiFilter (UI-31), but it carries its visible name the same way.
function SearchField({ value, onChange, onEscape }: { value: string; onChange: (v: string) => void; onEscape: (e: KeyboardEvent) => void }): JSX.Element {
  return (
    <Labeled label="Search">
      {(id) => (
        <input
          type="search"
          aria-labelledby={id}
          className={SEARCH_FIELD}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Escape') onEscape(e)
          }}
        />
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
  blockOrder,
  onBlockOrder,
  depsOrder,
  onDepsOrder,
  highlight,
  onHighlight,
  hasController,
  waitsSelected,
  onToggleWaits,
  onAllWaits,
  search,
  onSearch,
  onSearchEscape,
}: ToolbarProps): JSX.Element {
  // Shown in the row of the Dependencies view, and in the lower block of Status.
  const milestoneFilter = (
    <MultiFilter
      label="Milestone filter"
      options={milestoneChips.map((c) => ({ key: c.key, label: c.label, swatch: c.color }))}
      selected={milestoneSelected}
      onToggle={onToggleMilestone}
      onSelectAll={() => onAllMilestones(true)}
      onSelectNone={() => onAllMilestones(false)}
    />
  )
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
        <SearchField value={search} onChange={onSearch} onEscape={onSearchEscape} />
        <MultiFilter
          label="Repos"
          options={repos.map((slug) => ({ key: slug, label: slug }))}
          selected={selected}
          onToggle={onToggleRepo}
          onSelectAll={() => onAllRepos(true)}
          onSelectNone={() => onAllRepos(false)}
          nameSelected
        />
        {view === 'deps' && milestoneFilter}
        {view === 'deps' && <Segments label="Sort" options={SORTS} value={depsOrder} onChange={onDepsOrder} />}
        {view === 'milestones' && <Segments label="Order" options={ORDERS} value={msOrder} onChange={onMsOrder} />}
        {view === 'milestones' && <Segments label="Blocks" options={BLOCK_ORDERS} value={blockOrder} onChange={onBlockOrder} />}
      </div>
      {/* On Status the columns name the state, so the legend gives way to the Waits filter. */}
      {view === 'status' ? (
        <>
          {milestoneFilter}
          <MultiFilter
            label="Waits"
            options={WAITS}
            selected={waitsSelected}
            onToggle={(key) => onToggleWaits(key as WaitKind)}
            onSelectAll={() => onAllWaits(true)}
            onSelectNone={() => onAllWaits(false)}
          />
        </>
      ) : (
        <ShapeLegend highlight={highlight} onHighlight={onHighlight} hasController={hasController} />
      )}
    </div>
  )
}

// A legend item is quiet until it is pointed at or pressed; pressed it gets a border and a surface,
// the same width as before, so its neighbours stay put.
function legendClass(on: boolean): string {
  return on
    ? 'inline-flex min-h-6 items-center gap-1.5 rounded-md border border-primary bg-surface-container-low px-1.5 text-on-surface pointer-coarse:min-h-11 pointer-coarse:min-w-11'
    : 'inline-flex min-h-6 items-center gap-1.5 rounded-md border border-transparent px-1.5 hover:border-outline hover:bg-surface-container-low pointer-coarse:min-h-11 pointer-coarse:min-w-11'
}

interface LegendProps {
  highlight: Highlight | null
  onHighlight: (h: Highlight) => void
}

function LegendButton({
  id,
  label,
  tooltip,
  highlight,
  onHighlight,
  children,
}: LegendProps & { id: Highlight; label: string; tooltip?: string; children: ReactNode }): JSX.Element {
  const on = highlight === id
  return (
    <button
      type="button"
      aria-pressed={on}
      aria-label={label}
      title={tooltip ?? `Highlight ${label}`}
      className={legendClass(on)}
      onClick={() => onHighlight(id)}
    >
      {children}
    </button>
  )
}

// The empty shape that is no state, for the blockade items of the legend.
const EMPTY_SHAPE = 'relative flex size-3.5 items-center justify-center overflow-hidden rounded-sm border border-outline bg-surface'
const SEPARATED = 'ml-1.5 border-l border-outline pl-1.5'
const CONTROLLER_TOOLTIP = 'The controller is working on this or will start it by itself'

// The blockade items: each draws the halves its issues show, on an empty shape that is no state.
const BLOCKADES: readonly { id: Highlight; label: string; left: boolean; right: boolean; clock: boolean }[] = [
  { id: 'blockedIssue', label: 'blocked by issue', left: true, right: false, clock: false },
  { id: 'blockedExternal', label: 'blocked external', left: false, right: true, clock: false },
  { id: 'dated', label: 'dated', left: false, right: true, clock: true },
]

// The states in the order of the status board, then the blockades, which can lie on every state
// and so stand apart behind a line; with controller stands last behind its own line, drawn as the
// to do shape with its border, and present only when an issue lies with the controller. Each item
// lights up its issues.
function ShapeLegend({ hasController, ...props }: LegendProps & { hasController: boolean }): JSX.Element {
  return (
    <ul aria-label="Legend" className="-ml-1.5 flex flex-wrap items-center gap-1 text-xs">
      {STATUS_ORDER.map((state) => (
        <li key={state} data-testid="legend-state">
          <LegendButton id={state} label={STATE_LABEL[state]} {...props}>
            <Block testId="legend-block" state={state} color="var(--neutral-mark)" className="size-3.5" />
            <span>{STATE_LABEL[state]}</span>
          </LegendButton>
        </li>
      ))}
      {BLOCKADES.map(({ id, label, ...signs }, i) => (
        <li key={id} className={i === 0 ? SEPARATED : undefined}>
          <LegendButton id={id} label={label} {...props}>
            <i data-testid={`legend-${id}`} className={EMPTY_SHAPE}>
              <Signs {...signs} />
            </i>
            <span>{label}</span>
          </LegendButton>
        </li>
      ))}
      {hasController && (
        <li className={SEPARATED}>
          <LegendButton id="controller" label="with controller" tooltip={CONTROLLER_TOOLTIP} {...props}>
            <Block testId="legend-controller" state="ready" controller color="var(--neutral-mark)" className="size-3.5" />
            <span>with controller</span>
          </LegendButton>
        </li>
      )}
    </ul>
  )
}
