import { Brain, Hand } from 'lucide-react'
import { type JSX, useMemo } from 'react'
import { inboxView } from '@/lib/inboxView'
import { useInbox } from '@/lib/queries'
import { useRepoFilter } from '@/lib/repoFilter'
import { MultiFilter } from '../filter'
import { SourceNotices } from '../SourceNotices'
import { AnswerRoleNotice } from './AnswerControls'
import { Contradictions, UncheckedNotices } from './Contradictions'
import { Stack } from './Stack'

// The two stacks of the Inbox side by side, under each other on a narrow screen, with a repo filter
// above them once there is more than one repo to choose from, and a line per requested repo that is
// not ready yet or failed.
export function Stacks(): JSX.Element {
  const { hidden, toggle, setAll } = useRepoFilter()
  const { data, error, isPending } = useInbox(hidden)
  const loading = isPending && !error

  const { repos, selected, filter, action, session, contradictions } = useMemo(() => inboxView(data, new Set(hidden)), [data, hidden])

  return (
    <div className="space-y-3">
      {filter && (
        <MultiFilter
          label="Repos"
          options={repos.map((r) => ({ key: r, label: r }))}
          selected={selected}
          onToggle={toggle}
          onSelectAll={() => setAll(repos, true)}
          onSelectNone={() => setAll(repos, false)}
          nameSelected
        />
      )}
      {/* An error hides the earlier answer in the stacks, so its lines go too. */}
      {data !== undefined && !error && (
        <>
          <SourceNotices sources={data.sources} requested={selected} />
          <AnswerRoleNotice role={data.answer_role} />
          <UncheckedNotices items={contradictions.unchecked} />
        </>
      )}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <Stack
          id="needs-action"
          title="Needs action"
          icon={Hand}
          items={action.items}
          error={error}
          loading={loading}
          empty={action.empty}
          answer={data?.answer_role?.ok === true}
        />
        <div className="space-y-6">
          <Stack
            id="needs-session"
            title="Needs session"
            icon={Brain}
            items={session.items}
            error={error}
            loading={loading}
            empty={session.empty}
            note={session.note}
          />
          {!error && contradictions.items.length > 0 && <Contradictions items={contradictions.items} loading={loading} />}
        </div>
      </div>
    </div>
  )
}
