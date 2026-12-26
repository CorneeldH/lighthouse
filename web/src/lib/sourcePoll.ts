import type { SourceStatus } from '@/api/lighthouse'

export const LOADING_POLL_MS = 2_000
export const FAILED_POLL_MS = 15_000

// The refetch interval of a page that reads per-repo sources: fast while a requested repo still
// loads or refreshes, every 15 s while only failed ones remain, else `normalMs`. A repo that is
// not requested does not count: its state is not something this page waits for.
export function sourcePollInterval(sources: readonly SourceStatus[], requested: ReadonlySet<string>, normalMs: number): number {
  const mine = sources.filter((s) => requested.has(s.slug))
  if (mine.some((s) => s.state === 'loading' || s.refreshing)) return LOADING_POLL_MS
  if (mine.some((s) => s.state === 'failed')) return FAILED_POLL_MS
  return normalMs
}

// Whether every requested repo is ready and current: until then an empty page may only be empty
// for now, so it never claims that nothing is there.
export function sourcesSettled(sources: readonly SourceStatus[], requested: ReadonlySet<string>): boolean {
  return sources.filter((s) => requested.has(s.slug)).every((s) => s.state === 'ready' && !s.refreshing)
}
