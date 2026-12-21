import type { JSX } from 'react'
import { Stacks } from './Stacks'

// The landing tab: what waits on the human, in two stacks. The machine strip comes next.
export function InboxTab(): JSX.Element {
  return (
    <section aria-labelledby="inbox-heading" className="space-y-6">
      <div className="border-b border-outline-variant pb-1">
        <h2 id="inbox-heading" className="text-lg font-semibold text-on-surface">
          Inbox
        </h2>
      </div>
      <Stacks />
    </section>
  )
}
