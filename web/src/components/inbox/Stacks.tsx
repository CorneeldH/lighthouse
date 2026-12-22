import { Brain, Hand } from 'lucide-react'
import type { JSX } from 'react'
import { useInbox } from '@/lib/queries'
import { Stack } from './Stack'

// The two stacks of the Inbox side by side, under each other on a narrow screen.
export function Stacks(): JSX.Element {
  const { data, error, isPending } = useInbox()
  const loading = isPending && !error
  return (
    <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <Stack
        id="needs-action"
        title="Needs action"
        icon={Hand}
        items={data?.needs_action}
        error={error}
        loading={loading}
        empty={{
          what: 'Nothing needs your action.',
          next: 'An open question an agent asks on its issue, or an issue handed back for you to do, appears here.',
        }}
      />
      <Stack
        id="needs-session"
        title="Needs session"
        icon={Brain}
        items={data?.needs_session}
        error={error}
        loading={loading}
        empty={{
          what: 'Nothing needs a session.',
          next: 'An issue that waits for a design or planning session with you appears here.',
        }}
      />
    </div>
  )
}
