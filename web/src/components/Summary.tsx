import type { JSX } from 'react'
import { splitDeferred } from '@/lib/deferred'
import { useCleanup, useQuestions, useReturned, useRuns } from '@/lib/queries'
import { panelRole, roleClass } from './role'

interface Tile {
  id: string
  label: string
  // undefined while loading or failed.
  count: number | undefined
}

export function Summary(): JSX.Element {
  const questions = useQuestions()
  const returned = useReturned()
  const runs = useRuns()
  const cleanup = useCleanup()
  const split = runs.data ? splitDeferred(runs.data.deferred) : undefined
  const tiles: Tile[] = [
    { id: 'questions', label: 'Questions', count: questions.data?.length },
    { id: 'returned', label: 'Returned', count: returned.data?.length },
    { id: 'running', label: 'Running', count: runs.data?.runs.filter((r) => r.state === 'open').length },
    { id: 'parked', label: 'Parked', count: runs.data?.runs.filter((r) => r.state === 'parked').length },
    { id: 'queue', label: 'Queue', count: split?.queue.length },
    { id: 'night', label: 'Night', count: split?.night.length },
    { id: 'cleanup', label: 'To clean up', count: cleanup.data?.length },
  ]
  // The name of a tile is its visible text, count first (WCAG 2.5.3): no aria-label that reorders it.
  return (
    <nav aria-label="Summary" className="grid grid-cols-4 gap-2 sm:grid-cols-7">
      {tiles.map((t) => (
        <a
          key={t.id}
          href={`#${t.id}`}
          className="flex flex-col items-center gap-1 rounded-lg border border-border bg-card px-1 py-2 text-center text-xs"
        >
          <span data-role={panelRole(t.id, t.count)} className={`min-w-8 rounded-md px-2 py-0.5 text-base font-semibold ${roleClass(panelRole(t.id, t.count))}`}>
            {t.count ?? (
              <>
                <span aria-hidden="true">–</span>
                <span className="sr-only">unavailable</span>
              </>
            )}
          </span>
          <span>{t.label}</span>
        </a>
      ))}
    </nav>
  )
}
