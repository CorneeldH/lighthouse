import { Brain, Hand } from 'lucide-react'
import { type JSX, useMemo, useState } from 'react'
import type { InboxItem } from '@/lib/api'
import { loadHiddenRepos, saveHiddenRepos } from '@/lib/inboxPrefs'
import { useInbox } from '@/lib/queries'
import { MultiFilter } from '../filter'
import { Stack } from './Stack'

// What an empty stack says when the repo filter hid its items: the next step is the filter (UI-16).
const FILTERED = { what: 'Nothing in the selected repos.', next: 'Switch on more repos in the Repos filter above.' }

// The two stacks of the Inbox side by side, under each other on a narrow screen, with a repo filter
// above them once the items come from more than one repo.
export function Stacks(): JSX.Element {
  const { data, error, isPending } = useInbox()
  const loading = isPending && !error
  const [hidden, setHidden] = useState(() => new Set(loadHiddenRepos()))

  const repos = useMemo(
    () => [...new Set([...(data?.needs_action ?? []), ...(data?.needs_session ?? [])].map((i) => i.repo))].sort(),
    [data],
  )
  const selected = useMemo(() => new Set(repos.filter((r) => !hidden.has(r))), [repos, hidden])
  const filtering = repos.length > 1 && selected.size < repos.length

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
  const shown = (items: InboxItem[] | undefined) => (items && filtering ? items.filter((i) => selected.has(i.repo)) : items)
  // An empty stack that only the filter emptied says so, never "nothing needs you".
  const empty = (items: InboxItem[] | undefined, plain: { what: string; next: string }) =>
    filtering && (items?.length ?? 0) > 0 ? FILTERED : plain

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
          items={shown(data?.needs_action)}
          error={error}
          loading={loading}
          empty={empty(data?.needs_action, {
            what: 'Nothing needs your action.',
            next: 'An open question an agent asks on its issue, or an issue handed back for you to do, appears here.',
          })}
        />
        <Stack
          id="needs-session"
          title="Needs session"
          icon={Brain}
          items={shown(data?.needs_session)}
          error={error}
          loading={loading}
          empty={empty(data?.needs_session, {
            what: 'Nothing needs a session.',
            next: 'An issue that waits for a design or planning session with you appears here.',
          })}
        />
      </div>
    </div>
  )
}
