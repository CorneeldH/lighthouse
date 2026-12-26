import { CircleExclamationPoint, LoaderCircle } from 'lucide-react'
import type { JSX } from 'react'
import type { SourceStatus } from '@/api/lighthouse'
import { formatClock } from '@/lib/format'

// The next step of a failed refresh (UI-16): the page polls a failed repo again by itself. Only a
// repo with data gets it: a repo without data may be one serve could not open (no token, a load
// error), which no retry recovers.
const RETRY = '. The page retries by itself.'

// The text of one source, or null when it asks for no line.
function noticeText(s: SourceStatus): string | null {
  if (s.state === 'failed') {
    // Without a closing full stop, so RETRY can follow it, and without a leading slug: the line
    // names the repo already.
    const own = `${s.slug}: `
    const error = s.error?.startsWith(own) ? s.error.slice(own.length) : s.error
    if (!s.built_at) return `${s.slug}: ${(error || 'refresh failed').replace(/\.$/, '')}.`
    return `${s.slug}: refresh failed, showing data from ${formatClock(s.built_at)}. ${(error || 'unknown error').replace(/\.$/, '')}`
  }
  if (s.state === 'loading') return `${s.slug}: loading…`
  if (s.refreshing) {
    return s.built_at ? `${s.slug}: refreshing, showing data from ${formatClock(s.built_at)}` : `${s.slug}: refreshing…`
  }
  return null
}

// One line per requested repo that is not plainly ready, above the content of a tab: a failed repo
// is an alert, a loading or refreshing one a status (UI-27). The data of the other repos stays.
export function SourceNotices({ sources, requested }: { sources: SourceStatus[]; requested: ReadonlySet<string> }): JSX.Element | null {
  const lines = sources.filter((s) => requested.has(s.slug)).flatMap((s) => {
    const text = noticeText(s)
    return text === null ? [] : [{ source: s, text }]
  })
  if (lines.length === 0) return null
  return (
    <div className="space-y-1 text-sm wrap-anywhere">
      {lines.map(({ source, text }) =>
        source.state === 'failed' ? (
          <p key={source.slug} role="alert" className="flex items-start gap-2 text-on-surface">
            <CircleExclamationPoint aria-hidden className="mt-0.5 size-4 flex-none text-error-mark" />
            <span>
              {text}
              {source.built_at && <span className="text-on-surface-variant">{RETRY}</span>}
            </span>
          </p>
        ) : (
          <p key={source.slug} role="status" className="flex items-start gap-2 text-on-surface-variant">
            <LoaderCircle aria-hidden className="mt-0.5 size-4 flex-none animate-spin" />
            <span>{text}</span>
          </p>
        ),
      )}
    </div>
  )
}
