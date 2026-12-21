import { Pencil } from 'lucide-react'
import type { JSX } from 'react'
import type { Settings } from '@/api/lighthouse'
import { LINK_CLASS } from '@/components/linkClass'
import { roleClass } from '@/components/role'
import { useAllSettings, useLevelRepos } from '@/lib/queries'
import { changesText, localChanges } from '@/lib/settings'

// A settings branch without a PR, on every tab: the change is on the branch but nobody sees it
// until a PR is made in Steer. A round whose PR merged or closed has nothing waiting: Steer
// offers Discard there and the bar stays away, as with an open PR. Reads the same get-settings
// queries as Steer, no poller of its own.
function waiting(s: Settings | undefined): s is Settings {
  return s !== undefined && s.branch.exists && (s.branch.pr ?? null) === null
}

export function SettingsBar(): JSX.Element | null {
  const repos = useLevelRepos()
  const available = (repos.data ?? []).filter((r) => r.available).map((r) => r.repo)
  const open = useAllSettings(available)
    .map((q) => q.data)
    .filter(waiting)
  if (open.length === 0) return null
  return (
    <div role="status" aria-label="Settings not in a PR" className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-lg bg-surface-raised px-4 py-2 text-sm">
      <span className={`inline-flex items-center gap-1 rounded-full px-2 text-xs ${roleClass('act')}`}>
        <Pencil aria-hidden className="size-3" />
        Settings
      </span>
      <ul className="flex flex-wrap gap-x-4">
        {open.map((s) => (
          <li key={s.repo}>{`${s.repo}: ${changesText(localChanges(s))}`}</li>
        ))}
      </ul>
      <a href="#steer" className={LINK_CLASS}>
        Open Steer
      </a>
    </div>
  )
}
