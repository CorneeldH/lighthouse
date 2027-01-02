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

const HEADING = 'text-2xs font-semibold uppercase tracking-wider text-muted-foreground'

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
  'inline-flex min-h-6 items-center gap-1.5 rounded-md border border-outline px-2 py-0.5 text-left text-xs font-medium text-on-surface hover:bg-surface-container-low data-popup-open:bg-surface-container-high pointer-coarse:min-h-11 pointer-coarse:min-w-11'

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

// What the trigger says: the reader sees how much of the filter is on without opening it, and with
// `names` also which options, up to FILTER_CHIP_LIMIT of them.
function filterSummary(on: FilterOption[], total: number, names: boolean): string {
  if (on.length === total) return `All (${total})`
  if (on.length === 0) return 'None'
  const count = `${on.length} of ${total}`
  if (!names) return count
  const rest = on.length - FILTER_CHIP_LIMIT
  const shown = on.slice(0, FILTER_CHIP_LIMIT).map((o) => o.label).join(', ')
  return `${count}: ${shown}${rest > 0 ? ` +${rest} more` : ''}`
}

interface MultiFilterProps {
  label: string
  options: FilterOption[]
  selected: ReadonlySet<string>
  onToggle: (key: string) => void
  onSelectAll: () => void
  onSelectNone: () => void
  // Name the options that are on in the dropdown trigger: for a filter with short labels.
  nameSelected?: boolean
}

// A multi-select filter under a visible name. Up to FILTER_CHIP_LIMIT options it is a row of filter
// chips; above that a dropdown with a checkbox per option and Select all / Select none (UI-31).
export function MultiFilter({ label, options, selected, onToggle, onSelectAll, onSelectNone, nameSelected = false }: MultiFilterProps): JSX.Element {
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
  const on = options.filter((o) => selected.has(o.key))
  return (
    <Labeled label={label}>
      {(id) => (
        <DropdownMenu>
          <DropdownMenuTrigger aria-labelledby={`${id} ${summaryId}`} className={TRIGGER}>
            <span id={summaryId} className="min-w-0 wrap-anywhere">
              {filterSummary(on, options.length, nameSelected)}
            </span>
            <ChevronDown aria-hidden className="size-3 shrink-0" />
          </DropdownMenuTrigger>
          <DropdownMenuContent aria-label={label}>
            <DropdownMenuItem closeOnClick={false} disabled={on.length === options.length} onClick={onSelectAll}>
              Select all
            </DropdownMenuItem>
            <DropdownMenuItem closeOnClick={false} disabled={on.length === 0} onClick={onSelectNone}>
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

// A single choice of a few options: a filled `primary` segment in an outlined track. Written out in
// full for Tailwind (UI-11: hover, selected and focus-visible come from the global ring).
function segmentClass(on: boolean): string {
  return on
    ? 'min-h-6 rounded-full bg-primary px-3 py-0.5 text-xs font-semibold text-on-primary pointer-coarse:min-h-11 pointer-coarse:min-w-11'
    : 'min-h-6 rounded-full px-3 py-0.5 text-xs font-medium text-on-surface-variant hover:bg-surface-container-high hover:text-on-surface pointer-coarse:min-h-11 pointer-coarse:min-w-11'
}

export function Segments<T extends string>({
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
