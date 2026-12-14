import type { LucideIcon } from 'lucide-react'
import type { JSX, ReactNode } from 'react'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { forgeErrorText } from '@/lib/api'
import { roleClass } from './role'

interface PanelProps {
  // Anchor for the overview.
  id: string
  title: string
  icon: LucideIcon
  count?: number
  // Announce title and count as a status (UI-27).
  announceCount?: boolean
  error: unknown
  loading: boolean
  // Formats the error; defaults to the forge wording.
  errorText?: (error: unknown) => string
  children: ReactNode
}

// A neutral count; with `announce` it is a status that reads title and count (UI-27).
function CountPill({ title, count, announce }: { title: string; count: number; announce: boolean }): JSX.Element {
  const items = count === 1 ? 'item' : 'items'
  return (
    <span role={announce ? 'status' : undefined} className={`rounded-full ${roleClass('neutral')} px-2 py-0.5 text-xs font-medium`} title={`${count} ${items}`}>
      {announce && <span className="sr-only">{title}: </span>}
      {count}
      <span className="sr-only"> {items}</span>
    </span>
  )
}

export function Panel({
  id,
  title,
  icon: Icon,
  count,
  announceCount = false,
  error,
  loading,
  errorText = forgeErrorText,
  children,
}: PanelProps): JSX.Element {
  const hasError = error !== null && error !== undefined
  return (
    <Card id={id} role="region" aria-label={title} className="scroll-mt-4 overflow-visible">
      <CardHeader>
        <div className="flex items-center gap-3">
          <span className={`inline-flex size-8 items-center justify-center rounded-md ${roleClass('neutral')}`}>
            <Icon aria-hidden className="size-4" />
          </span>
          <CardTitle>{title}</CardTitle>
          {count !== undefined && <CountPill title={title} count={count} announce={announceCount} />}
        </div>
      </CardHeader>
      <CardContent className="space-y-3">
        {hasError && <p role="alert">{errorText(error)}</p>}
        {loading && <p>Loading…</p>}
        {children}
      </CardContent>
    </Card>
  )
}
