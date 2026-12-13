import { Monitor, Moon, Sun } from 'lucide-react'
import { type JSX, useEffect, useState } from 'react'
import { applyTheme, loadTheme, saveTheme, type ThemeMode } from '@/lib/theme'

const MODES: { mode: ThemeMode; label: string; Icon: typeof Monitor }[] = [
  { mode: 'system', label: 'System', Icon: Monitor },
  { mode: 'light', label: 'Light', Icon: Sun },
  { mode: 'dark', label: 'Dark', Icon: Moon },
]

export function ThemeToggle(): JSX.Element {
  const [mode, setMode] = useState<ThemeMode>(loadTheme)
  useEffect(() => applyTheme(mode), [mode])
  const pick = (next: ThemeMode) => {
    setMode(next)
    saveTheme(next)
  }
  return (
    <div role="group" aria-label="Theme" className="inline-flex gap-1">
      {MODES.map(({ mode: m, label, Icon }) => (
        <button
          key={m}
          type="button"
          aria-pressed={mode === m}
          onClick={() => pick(m)}
          className={
            mode === m
              ? 'inline-flex min-h-6 items-center gap-1 rounded-full bg-surface-container-high px-3 py-1 text-sm font-medium text-on-surface pointer-coarse:min-h-11'
              : 'inline-flex min-h-6 items-center gap-1 rounded-full px-3 py-1 text-sm text-on-surface-variant hover:bg-surface-container-high hover:text-on-surface pointer-coarse:min-h-11'
          }
        >
          <Icon aria-hidden className="size-4" />
          {label}
        </button>
      ))}
    </div>
  )
}
