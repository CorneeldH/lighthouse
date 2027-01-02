import { type JSX, useCallback, useEffect, useState } from 'react'
import { confirmTabSwitch } from '@/lib/unsavedGuard'

export type TabId = 'inbox' | 'intent' | 'telemetry' | 'steer'

const TABS: Array<{ id: TabId; label: string }> = [
  { id: 'inbox', label: 'Inbox' },
  { id: 'intent', label: 'Intent' },
  { id: 'telemetry', label: 'Telemetry' },
  { id: 'steer', label: 'Steer' },
]

function fromHash(): TabId {
  const hash = window.location.hash
  // #priorities is the old name of the Intent tab; a saved link still lands there.
  if (hash === '#intent' || hash === '#priorities') return 'intent'
  if (hash === '#telemetry' || hash.startsWith('#telemetry/')) return 'telemetry'
  // #levels is the old name of the Steer tab; a saved link still lands there.
  if (hash === '#steer' || hash === '#levels') return 'steer'
  // #controller is the old name of the landing tab; empty and unknown hashes land here too.
  return 'inbox'
}

export type TelemetryRoute = { view: 'overview' } | { view: 'trajectory'; id: number }

// The telemetry view the hash asks for; anything but `#telemetry/trajectory/<id>` is the overview.
// Beside the tab bar that owns the hash.
// eslint-disable-next-line react-refresh/only-export-components
export function telemetryRoute(): TelemetryRoute {
  const m = /^#telemetry\/trajectory\/(\d+)$/.exec(window.location.hash)
  return m === null ? { view: 'overview' } : { view: 'trajectory', id: Number(m[1]) }
}

// The hook lives beside the component it drives (one tab bar, one hook).
// eslint-disable-next-line react-refresh/only-export-components
export function useHashTab(): [TabId, (t: TabId) => void] {
  const [tab, setTabState] = useState<TabId>(fromHash)
  useEffect(() => {
    const onChange = () => setTabState(fromHash())
    window.addEventListener('hashchange', onChange)
    return () => window.removeEventListener('hashchange', onChange)
  }, [])
  const setTab = useCallback((t: TabId) => {
    setTabState(t)
    const hash = t === 'inbox' ? '' : `#${t}`
    history.replaceState(null, '', `${window.location.pathname}${window.location.search}${hash}`)
  }, [])
  return [tab, setTab]
}

export function Tabs({ active, onChange }: { active: TabId; onChange: (t: TabId) => void }): JSX.Element {
  return (
    <div role="tablist" aria-label="Views" className="flex flex-wrap gap-1">
      {TABS.map((t) => {
        const on = t.id === active
        return (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={on}
            className={`min-h-6 rounded-full px-4 py-2 text-sm font-medium pointer-coarse:min-h-11 ${
              on
                ? 'bg-surface-container-high text-on-surface'
                : 'text-on-surface-variant hover:bg-surface-container hover:text-on-surface'
            }`}
            onClick={() => {
              // An edited setting that is not saved asks first (unsavedGuard).
              if (on || confirmTabSwitch()) onChange(t.id)
            }}
          >
            {t.label}
          </button>
        )
      })}
    </div>
  )
}
