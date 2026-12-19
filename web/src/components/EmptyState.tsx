import type { JSX } from 'react'

// UI-16: an empty region says what belongs here and the next step, never a blank area.
export function EmptyState({ what, next }: { what: string; next: string }): JSX.Element {
  return (
    <>
      <p>{what}</p>
      <p className="text-muted-foreground">{next}</p>
    </>
  )
}
