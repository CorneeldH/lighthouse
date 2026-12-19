import { useQueryClient } from '@tanstack/react-query'
import { RefreshCw } from 'lucide-react'
import { type JSX, useState, useSyncExternalStore } from 'react'
import { SERVER_DOWN_STEP } from '@/lib/api'
import { formatAgo } from '@/lib/format'
import { useNow } from '@/lib/now'
import { useUiStatus, useVersion } from '@/lib/queries'
import { roleClass } from './role'
import { ThemeToggle } from './ThemeToggle'

// The oldest dataUpdatedAt > 0 over every query in the cache; 0 when none has data.
function useOldestUpdate(): number {
  const cache = useQueryClient().getQueryCache()
  return useSyncExternalStore(
    (notify) => cache.subscribe(notify),
    () => {
      const stamps = cache
        .getAll()
        .map((q) => q.state.dataUpdatedAt)
        .filter((t) => t > 0)
      return stamps.length === 0 ? 0 : Math.min(...stamps)
    },
  )
}

// Shown only when the UI embedded in this binary does not match web/ of the build.
function StaleUiBanner(): JSX.Element | null {
  const { data } = useUiStatus()
  if (data?.status !== 'stale') return null
  return (
    <p role="alert" className={`mt-1 rounded-md px-2 py-1 text-sm ${roleClass('wait')}`}>
      Oude web-UI: de ingebouwde UI hoort niet bij web/ van deze build. Zie docs/install.md, Build from a clone.
    </p>
  )
}

export function Header(): JSX.Element {
  const queryClient = useQueryClient()
  const { data, error } = useVersion()
  const now = useNow()
  const updatedAt = useOldestUpdate()
  // True from the click until every refetch has settled, failed ones included.
  const [refreshing, setRefreshing] = useState(false)
  const refresh = () => {
    setRefreshing(true)
    void queryClient.refetchQueries().finally(() => setRefreshing(false))
  }
  return (
    <header className="flex flex-wrap items-center justify-between gap-4 bg-surface-container-low px-4 py-3 text-on-surface">
      <div>
        <div className="flex items-center gap-2">
          <h1 className="flex items-center gap-2 text-xl font-semibold">
            <span data-testid="brand-dot" aria-hidden className="size-3 rounded-full bg-brand-mark" />
            lighthouse
          </h1>
          {data && (
            <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${roleClass('neutral')}`}>
              <span className="sr-only">version </span>
              {data}
            </span>
          )}
        </div>
        {error && <p role="alert">API unreachable{SERVER_DOWN_STEP}</p>}
        <StaleUiBanner />
      </div>
      <div className="flex flex-wrap items-center gap-4 text-sm">
        <span>
          {updatedAt > 0 && `updated ${formatAgo(now, updatedAt)}`}
          {updatedAt > 0 && refreshing && ' · '}
          {/* Only the refresh is announced; the age changes every minute and stays silent. */}
          <span aria-live="polite">{refreshing && 'refreshing…'}</span>
        </span>
        <ThemeToggle />
        <button
          type="button"
          className="inline-flex min-h-6 items-center gap-2 rounded-full bg-surface-container-high px-4 py-1 text-sm font-medium text-on-surface hover:bg-surface-container disabled:opacity-60 pointer-coarse:min-h-11"
          onClick={refresh}
          disabled={refreshing}
          aria-busy={refreshing}
        >
          <RefreshCw aria-hidden className={refreshing ? 'size-4 animate-spin' : 'size-4'} />
          {refreshing ? 'Refreshing…' : 'Refresh'}
        </button>
      </div>
    </header>
  )
}
