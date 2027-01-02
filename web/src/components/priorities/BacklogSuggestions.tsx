import { CircleExclamationPoint, LoaderCircle } from 'lucide-react'
import type { JSX, ReactNode } from 'react'
import type { BacklogReport } from '@/api/lighthouse'
import { formatClock, formatDate } from '@/lib/format'
import { useBacklogSuggestions } from '@/lib/priorities/useBacklogSuggestions'

const numbers = (issues: number[] | null): string => (issues ?? []).map((n) => `#${n}`).join(' ')

function Kind({ title, children }: { title: string; children: ReactNode[] }): JSX.Element | null {
  if (children.length === 0) return null
  return (
    <section className="flex flex-col gap-1">
      <h5 className="text-xs font-semibold text-muted-foreground">{title}</h5>
      <ul className="flex flex-col gap-1.5 text-sm">{children}</ul>
    </section>
  )
}

function Item({ head, reason, basis }: { head: string; reason: string; basis?: string }): JSX.Element {
  return (
    <li>
      <b className="font-medium">{head}</b>
      <span className="text-muted-foreground">{` — ${reason}`}</span>
      {basis !== undefined && basis !== '' && <span className="block text-xs text-muted-foreground">{`basis: ${basis}`}</span>}
    </li>
  )
}

// One block per kind of suggestion, each with its reason; a kind without entries is left out.
function Suggestions({ report }: { report: BacklogReport }): JSX.Element {
  const s = report.suggestions
  return (
    <div className="flex flex-col gap-3">
      <Kind title="Groups">
        {(s.groups ?? []).map((g) => (
          <Item key={g.title} head={`${g.title} (${numbers(g.issues)})`} reason={g.reason} />
        ))}
      </Kind>
      <Kind title="Fits an open milestone">
        {(s.fits ?? []).map((f) => (
          <Item key={f.issue} head={`#${f.issue} → milestone ${f.milestone}`} reason={f.reason} basis={f.basis} />
        ))}
      </Kind>
      <Kind title="New milestones">
        {(s.new_milestones ?? []).map((m) => (
          <Item key={m.title} head={`${m.title} (${numbers(m.issues)})`} reason={m.reason} />
        ))}
      </Kind>
      <Kind title="Obsolete">
        {(s.obsolete ?? []).map((o) => (
          <Item key={o.issue} head={`#${o.issue}`} reason={o.reason} />
        ))}
      </Kind>
    </div>
  )
}

function Problem({ children }: { children: ReactNode }): JSX.Element {
  return (
    <p role="alert" className="flex items-start gap-2 text-sm text-on-surface">
      <CircleExclamationPoint aria-hidden className="mt-0.5 size-4 flex-none text-error-mark" />
      <span>{children}</span>
    </p>
  )
}

const madeOn = (iso: string): string => `made on ${formatDate(iso)}, ${formatClock(iso)}`

// What the panel says about the judgment: the suggestions, or why there are none.
function Body({ report, pending, loading }: { report: BacklogReport | null; pending: boolean; loading: boolean }): JSX.Element {
  if (pending) {
    return (
      <div className="text-sm text-muted-foreground">
        <p>The backlog has not been read yet.</p>
        <p>The suggestions appear once the server has read the planning of this repo.</p>
      </div>
    )
  }
  if (report === null) return <p className="text-sm text-muted-foreground">{loading ? 'Loading…' : ''}</p>
  if (report.generated_at === '' && report.running) {
    return <p className="text-sm text-muted-foreground">The first judgment is running; the suggestions appear here when it is done.</p>
  }
  if (report.generated_at === '') {
    return (
      <div className="text-sm text-muted-foreground">
        <p>No judgment yet.</p>
        <p>Press Judge now to have the open issues without a milestone judged.</p>
      </div>
    )
  }
  return <Suggestions report={report} />
}

function JudgeButton({ running, onClick }: { running: boolean; onClick: () => void }): JSX.Element {
  return (
    <button
      type="button"
      disabled={running}
      aria-busy={running}
      className="inline-flex min-h-6 items-center gap-2 rounded-full bg-surface-container-high px-3 py-1 text-xs font-medium text-on-surface hover:bg-surface-container disabled:opacity-60 pointer-coarse:min-h-11"
      onClick={onClick}
    >
      {running && <LoaderCircle aria-hidden className="size-3.5 animate-spin" />}
      {running ? 'A judgment is running' : 'Judge now'}
    </button>
  )
}

function Panel({ repo, heading }: { repo: string; heading: string }): JSX.Element {
  const { report, pending, loading, running, start, error } = useBacklogSuggestions(repo)
  const made = report !== null && report.generated_at !== ''
  return (
    <section aria-label={heading} className="flex flex-col gap-3 rounded-md bg-surface p-3 sm:col-span-3">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h4 className="text-compact font-semibold">{heading}</h4>
        {/* The time of the judgment changes when a run ends: announced; the age never ticks here. */}
        <span role="status" className="text-xs text-muted-foreground">
          {made ? madeOn(report.generated_at) : ''}
        </span>
        <span className="ml-auto">
          <JudgeButton running={running} onClick={start} />
        </span>
      </div>
      {report !== null && report.last_error !== '' && (
        <Problem>
          {`The last judgment failed: ${report.last_error}.${made ? ` These suggestions are from the judgment ${madeOn(report.generated_at)}.` : ''}`}
        </Problem>
      )}
      {error !== null && <Problem>{`Could not reach the judgment: ${error}. Try Judge now again, or reload the page.`}</Problem>}
      <Body report={report} pending={pending} loading={loading} />
    </section>
  )
}

// One panel per repo in view: the judgment is per repo, so each has its own read and its own button.
export function BacklogSuggestions({ repos }: { repos: string[] }): JSX.Element {
  return (
    <>
      {repos.map((repo) => (
        <Panel key={repo} repo={repo} heading={repos.length > 1 ? `Suggestions · ${repo}` : 'Suggestions'} />
      ))}
    </>
  )
}
