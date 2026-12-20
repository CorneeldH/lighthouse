import { Check, ChevronDown } from 'lucide-react'
import { type JSX, type ReactNode, useId } from 'react'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

// UI-31: a multi-select filter with more options than this is a dropdown, not a row of chips.
export const FILTER_CHIP_LIMIT = 5

export const HEADING = 'text-2xs font-semibold uppercase tracking-wider text-muted-foreground'

export interface FilterOption {
  key: string
  label: string
  // A colour swatch before the label, when the option is also the legend of a colour.
  swatch?: string
}

// Written out in full: Tailwind only generates classes it finds whole in the source (UI-11: hover
// and focus-visible come from the global ring). A filter chip is outlined when off and tonal with
// a check when on; the dropdown trigger has the outlined look plus a chevron.
function chipClass(on: boolean): string {
  return on
    ? 'inline-flex min-h-6 items-center gap-1.5 rounded-md border border-transparent bg-surface-container-high px-2 py-0.5 text-xs font-medium text-on-surface pointer-coarse:min-h-11 pointer-coarse:min-w-11'
    : 'inline-flex min-h-6 items-center gap-1.5 rounded-md border border-outline px-2 py-0.5 text-xs font-medium text-on-surface-variant hover:bg-surface-container-low hover:text-on-surface pointer-coarse:min-h-11 pointer-coarse:min-w-11'
}

const TRIGGER =
  'inline-flex min-h-6 items-center gap-1.5 rounded-md border border-outline px-2 py-0.5 text-xs font-medium text-on-surface hover:bg-surface-container-low data-popup-open:bg-surface-container-high pointer-coarse:min-h-11 pointer-coarse:min-w-11'

// A control group with its visible name; the name is also the accessible name of the group.
export function Labeled({ label, children }: { label: string; children: (id: string) => ReactNode }): JSX.Element {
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

function Swatch({ color }: { color: string }): JSX.Element {
  return <i aria-hidden className="inline-block size-2.5 shrink-0 rounded-sm" style={{ background: color }} />
}

function Chip({ on, onClick, children }: { on: boolean; onClick: () => void; children: ReactNode }): JSX.Element {
  return (
    <button type="button" aria-pressed={on} className={chipClass(on)} onClick={onClick}>
      {on ? <Check aria-hidden className="size-3" /> : <span aria-hidden className="inline-block size-3" />}
      {children}
    </button>
  )
}

// What the trigger says: the reader sees how much of the filter is on without opening it.
function filterSummary(on: number, total: number): string {
  if (on === total) return `All (${total})`
  if (on === 0) return 'None'
  return `${on} of ${total}`
}

interface MultiFilterProps {
  label: string
  options: FilterOption[]
  selected: ReadonlySet<string>
  onToggle: (key: string) => void
  onSelectAll: () => void
  onSelectNone: () => void
}

// A multi-select filter under a visible name. Up to FILTER_CHIP_LIMIT options it is a row of filter
// chips; above that a dropdown with a checkbox per option and Select all / Select none (UI-31).
export function MultiFilter({ label, options, selected, onToggle, onSelectAll, onSelectNone }: MultiFilterProps): JSX.Element {
  const summaryId = useId()
  if (options.length <= FILTER_CHIP_LIMIT) {
    return (
      <Labeled label={label}>
        {(id) => (
          <div role="group" aria-labelledby={id} className="flex flex-wrap gap-1.5">
            {options.map((o) => (
              <Chip key={o.key} on={selected.has(o.key)} onClick={() => onToggle(o.key)}>
                {o.swatch !== undefined && <Swatch color={o.swatch} />}
                {o.label}
              </Chip>
            ))}
          </div>
        )}
      </Labeled>
    )
  }
  const on = options.filter((o) => selected.has(o.key)).length
  return (
    <Labeled label={label}>
      {(id) => (
        <DropdownMenu>
          <DropdownMenuTrigger aria-labelledby={`${id} ${summaryId}`} className={TRIGGER}>
            <span id={summaryId}>{filterSummary(on, options.length)}</span>
            <ChevronDown aria-hidden className="size-3" />
          </DropdownMenuTrigger>
          <DropdownMenuContent aria-label={label}>
            <DropdownMenuItem closeOnClick={false} disabled={on === options.length} onClick={onSelectAll}>
              Select all
            </DropdownMenuItem>
            <DropdownMenuItem closeOnClick={false} disabled={on === 0} onClick={onSelectNone}>
              Select none
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            {options.map((o) => (
              <DropdownMenuCheckboxItem key={o.key} checked={selected.has(o.key)} onCheckedChange={() => onToggle(o.key)}>
                {o.swatch !== undefined && <Swatch color={o.swatch} />}
                <span>{o.label}</span>
              </DropdownMenuCheckboxItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </Labeled>
  )
}
