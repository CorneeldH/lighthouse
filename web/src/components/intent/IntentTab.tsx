import { type JSX, useState } from 'react'
import { PrioritiesBody } from '@/components/priorities/PrioritiesTab'
import { loadPrefs, savePrefs } from '@/lib/priorities/prefs'
import { useLevelRepos, usePriorities } from '@/lib/queries'
import { initialRepo, storedHidden } from '@/lib/repoFilter'
import { Course } from './Course'
import { RepoPicker } from './RepoPicker'

// The Intent tab shows one repo. The list joins the repos of the priorities read and of the level
// read, so the choice stays when one of them fails.
export function IntentTab(): JSX.Element {
  const priorities = usePriorities([])
  const levels = useLevelRepos()
  const [chosen, setChosen] = useState(() => loadPrefs().repo)
  const repos = [...new Set([...(priorities.data?.sources ?? []).map((s) => s.slug), ...(levels.data ?? []).map((r) => r.repo)])]
  const repo = initialRepo(repos, storedHidden(), chosen)
  const choose = (slug: string) => {
    savePrefs({ ...loadPrefs(), repo: slug })
    setChosen(slug)
  }
  return (
    <div className="space-y-6">
      {repos.length > 0 && <RepoPicker repos={repos} value={repo} onChange={choose} />}
      {repo !== '' && <Course repo={repo} />}
      {/* Keyed on the repo: the body reads the prefs afresh and shows nothing of the previous repo. */}
      <PrioritiesBody key={repo} repo={repo} />
    </div>
  )
}
