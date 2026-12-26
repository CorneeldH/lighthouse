import { Brain, Hand } from 'lucide-react'
import { type JSX, useMemo, useState } from 'react'
import { loadHiddenRepos, saveHiddenRepos } from '@/lib/inboxPrefs'
import { inboxView } from '@/lib/inboxView'
import { useInbox } from '@/lib/queries'
import { MultiFilter } from '../filter'
import { Stack } from './Stack'

// The two stacks of the Inbox side by side, under each other on a narrow screen, with a repo filter
// above them once the items come from more than one repo.
export function Stacks(): JSX.Element {
  const [hidden, setHidden] = useState(() => new Set(loadHiddenRepos()))
  const { data, error, isPending } = useInbox([...hidden].sort())
  const loading = isPending && !error

  const { repos, selected, action, session } = useMemo(() => inboxView(data, hidden), [data, hidden])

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
  // Select all and Select none change only the repos in view: a repo without items keeps its choice.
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
      {repos.length > 1 && (
        <MultiFilter
          label="Repos"
          options={repos.map((r) => ({ key: r, label: r }))}
          selected={selected}
          onToggle={toggle}
          onSelectAll={() => all(true)}
          onSelectNone={() => all(false)}
        />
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
