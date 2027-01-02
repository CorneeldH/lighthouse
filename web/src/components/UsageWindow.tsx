import type { JSX } from 'react'
import { WindowReportState as State, type WindowReport } from '@/api/lighthouse'
import { formatAge, formatPct, formatReset } from '@/lib/format'
import { roleClass } from './role'

interface UsageWindowProps {
  label: string
  window: WindowReport
  now: Date
}

/** The badge beside the label; an ok window has none. */
function badge(w: WindowReport): { text: string; className: string } | null {
  switch (w.state) {
    case State.stale:
      return { text: `stale · ${formatAge(w.age_s ?? 0)}`, className: `${roleClass('wait')} font-medium` }
    case State.not_measurable:
      return { text: 'not measurable', className: 'bg-muted' }
    case State.absent:
      return { text: 'no window', className: 'bg-muted' }
    default:
      return null
  }
}

export function UsageWindow({ label, window: w, now }: UsageWindowProps): JSX.Element {
  const measured = w.state === State.ok || w.state === State.stale
  const hasBar = measured && w.pct !== null
  const state = badge(w)
  const reset = formatReset(w.reset_at, now)
  // A stale window dims its numbers but not its badge.
  const dim = w.state === State.stale ? 'opacity-60' : ''
  return (
    <div role="group" aria-label={label} className="space-y-1">
      <div className="flex items-center justify-between gap-2">
        <span className="font-medium">{label}</span>
        {hasBar && (
          <span className={dim} title={w.lower_bound ? 'lower bound' : undefined}>
            {formatPct(w.pct ?? 0, w.lower_bound)}
          </span>
        )}
        {state && <span className={`rounded px-1.5 text-xs ${state.className}`}>{state.text}</span>}
      </div>
      {hasBar && (
        <div
          role="progressbar"
          aria-label={label}
          aria-valuenow={w.pct ?? 0}
          aria-valuemin={0}
          aria-valuemax={100}
          className={`h-2 w-full rounded bg-muted ${dim}`}
        >
          <div
            className="h-2 rounded bg-primary"
            style={{ width: `${Math.min(100, Math.max(0, w.pct ?? 0))}%` }}
          />
        </div>
      )}
      {measured && (
        <p className={`text-sm text-muted-foreground ${dim}`}>
          {reset !== '' && <>resets {reset}</>}
          {w.state === State.ok && w.age_s !== null && (
            <>
              {reset !== '' && ' · '}measured {formatAge(w.age_s)} ago
            </>
          )}
        </p>
      )}
      {w.reason !== undefined && w.state !== State.ok && (
        <p className="text-sm text-muted-foreground">{w.reason}</p>
      )}
    </div>
  )
}
