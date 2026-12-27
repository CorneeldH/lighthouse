const KEY = 'lighthouse.inbox'

// The repos the reader switched off in the Inbox. Stored as the hidden ones, not the shown ones,
// so a repo that gets its first item later starts on: the Inbox never hides new work by default.
export function loadHiddenRepos(): string[] {
  try {
    const raw = localStorage.getItem(KEY)
    if (raw === null) return []
    const p = JSON.parse(raw) as { hidden?: unknown }
    if (Array.isArray(p.hidden) && p.hidden.every((r) => typeof r === 'string')) return p.hidden as string[]
  } catch {
    // localStorage blocked or corrupt: every repo on.
  }
  return []
}

export function saveHiddenRepos(hidden: string[]): void {
  try {
    localStorage.setItem(KEY, JSON.stringify({ hidden }))
  } catch {
    // Not persisting is fine.
  }
}
