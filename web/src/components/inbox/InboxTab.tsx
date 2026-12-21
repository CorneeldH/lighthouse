import type { JSX } from 'react'

// The landing tab. For now only the heading; the stacks and the machine strip come next.
export function InboxTab(): JSX.Element {
  return (
    <section aria-labelledby="inbox-heading" className="space-y-6">
      <div className="border-b border-outline-variant pb-1">
        <h2 id="inbox-heading" className="text-lg font-semibold text-on-surface">
          Inbox
        </h2>
      </div>
    </section>
  )
}
