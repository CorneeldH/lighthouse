import { Brain, Hand } from 'lucide-react'
import { type JSX, useMemo } from 'react'
import { type Tri, useInboxFilter } from '@/lib/inboxFilter'
import { inboxView } from '@/lib/inboxView'
import { useInbox } from '@/lib/queries'
import { useRepoFilter } from '@/lib/repoFilter'
import { MultiFilter, Segments } from '../filter'
import { SourceNotices } from '../SourceNotices'
import { AnswerRoleNotice } from './AnswerControls'
import { Contradictions, UncheckedNotices } from './Contradictions'
import { Stack } from './Stack'

const TRI: Array<{ id: Tri; label: string }> = [
  { id: 'all', label: 'All' },
  { id: 'yes', label: 'Yes' },
  { id: 'no', label: 'No' },
]

// The two stacks of the Inbox side by side, under each other on a narrow screen. Above them the
// filters: Repos once there is more than one repo to choose from, Milestone and Priority always;
// then a line per requested repo that is not ready yet or failed.
export function Stacks(): JSX.Element {
  const { hidden, toggle, setAll } = useRepoFilter()
  const { filter: triFilter, set } = useInboxFilter()
  const { data, error, isPending } = useInbox(hidden, triFilter)
  const { repos, selected, filter, action, session, contradictions, stale } = useMemo(
    () => inboxView(data, new Set(hidden), triFilter),
    [data, hidden, triFilter],
  )
  const loading = (isPending || stale) && !error

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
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
        <Segments label="Milestone" options={TRI} value={triFilter.milestone} onChange={(v) => set('milestone', v)} />
        <Segments label="Priority" options={TRI} value={triFilter.priority} onChange={(v) => set('priority', v)} />
      </div>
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
          title="Needs action now"
          icon={Hand}
          items={action.items}
          error={error}
          loading={loading}
          empty={action.empty}
          note={action.note}
          answer={data?.answer_role?.ok === true}
        />
        <div className="space-y-6">
          <Stack
            id="needs-session"
            title="Needs session now"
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
