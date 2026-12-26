import { Brain, Hand } from 'lucide-react'
import { type JSX, useMemo, useState } from 'react'
import { loadHiddenRepos, saveHiddenRepos } from '@/lib/inboxPrefs'
import { inboxView } from '@/lib/inboxView'
import { useInbox } from '@/lib/queries'
import { MultiFilter } from '../filter'
import { SourceNotices } from '../SourceNotices'
import { AnswerRoleNotice } from './AnswerControls'
import { Stack } from './Stack'

// The two stacks of the Inbox side by side, under each other on a narrow screen, with a repo filter
// above them once there is more than one repo to choose from, and a line per requested repo that is
// not ready yet or failed.
export function Stacks(): JSX.Element {
  const [hidden, setHidden] = useState(() => new Set(loadHiddenRepos()))
  const { data, error, isPending } = useInbox([...hidden].sort())
  const loading = isPending && !error

  const { repos, selected, filter, action, session } = useMemo(() => inboxView(data, hidden), [data, hidden])

  const store = (next: Set<string>) => {
    setHidden(next)
    saveHiddenRepos([...next].sort())
  }
  const toggle = (repo: string) => {
    const next = new Set(hidden)
    if (next.has(repo)) next.delete(repo)
    else next.add(repo)
    store(next)
  }
  // Select all and Select none change only the repos the server reports: a stored repo it no longer
  // knows keeps its choice.
  const all = (on: boolean) => {
    const next = new Set(hidden)
    for (const r of repos) {
      if (on) next.delete(r)
      else next.add(r)
    }
    store(next)
  }

  return (
    <div className="space-y-3">
      {filter && (
        <MultiFilter
          label="Repos"
          options={repos.map((r) => ({ key: r, label: r }))}
          selected={selected}
          onToggle={toggle}
          onSelectAll={() => all(true)}
          onSelectNone={() => all(false)}
        />
      )}
      {/* An error hides the earlier answer in the stacks, so its lines go too. */}
      {data !== undefined && !error && <SourceNotices sources={data.sources} requested={selected} />}
      {data !== undefined && !error && <AnswerRoleNotice role={data.answer_role} />}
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
      </div>
    </div>
  )
}
