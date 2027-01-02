import type { JSX } from 'react'

export interface EmptyLink {
  label: string
  href: string
}

// UI-16: an empty region says what belongs here and the next step, never a blank area. `links`
// are next steps elsewhere (the forge), opened in a new tab.
export function EmptyState({ what, next, links }: { what: string; next: string; links?: EmptyLink[] }): JSX.Element {
  return (
    <>
      <p>{what}</p>
      <p className="text-muted-foreground">{next}</p>
      {links !== undefined && links.length > 0 && (
        <ul className="flex flex-wrap gap-x-4 gap-y-1">
          {links.map((l) => (
            <li key={l.href}>
              <a href={l.href} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-6 items-center text-primary underline pointer-coarse:min-h-11">
                {`Search ${l.label} on the forge`}
              </a>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}
