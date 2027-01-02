import type { JSX } from 'react'

// The one repo the Intent tab shows.
export function RepoPicker({ repos, value, onChange }: { repos: string[]; value: string; onChange: (slug: string) => void }): JSX.Element {
  return (
    <div className="flex flex-wrap gap-3">
      <label htmlFor="intent-repo" className="flex flex-col text-sm">
        Repo
        <select
          id="intent-repo"
          className="min-h-9 rounded-md border border-outline bg-surface px-2 py-1 text-sm text-on-surface pointer-coarse:min-h-11"
          value={value}
          onChange={(e) => onChange(e.target.value)}
        >
          {repos.map((slug) => (
            <option key={slug} value={slug}>
              {slug}
            </option>
          ))}
        </select>
      </label>
    </div>
  )
}
