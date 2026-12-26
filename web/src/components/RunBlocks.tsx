import { Hourglass, Link2, Moon, Play, PauseCircle } from 'lucide-react'
import type { JSX } from 'react'
import type { DeferredView } from '@/api/lighthouse'
import { ApiError, RELOAD, SERVER_DOWN } from '@/lib/api'
import { splitDeferred } from '@/lib/deferred'
import { subjectKey } from '@/lib/subject'
import { useRuns } from '@/lib/queries'
import { EmptyState } from './EmptyState'
import { roleClass } from './role'
import { RunSubject } from './RunSubject'
import { Panel } from './Panel'
import { RunRow } from './RunRow'

function runsErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    return `Runs unavailable: ${err.detail === '' ? `HTTP ${err.status}` : err.detail}${RELOAD}`
  }
  return SERVER_DOWN
}

const shortErrorText = (): string => `Runs unavailable${RELOAD}`

function RunsBlock({
  id,
  title,
  state,
  icon,
  empty,
  note,
  primary = false,
}: {
  id: string
  title: string
  state: 'open' | 'parked'
  icon: typeof Play
  empty: { what: string; next: string }
  note?: string
  primary?: boolean
}): JSX.Element {
  const { data, error, isPending } = useRuns()
  const runs = data?.runs.filter((r) => r.state === state)
  return (
    <Panel
      id={id}
      title={title}
      icon={icon}
      count={runs?.length}
      announceCount
      error={error}
      errorText={primary ? runsErrorText : shortErrorText}
      loading={isPending && !error}
    >
      {note && <p className="text-muted-foreground">{note}</p>}
      {runs && runs.length === 0 && <EmptyState what={empty.what} next={empty.next} />}
      {runs && runs.length > 0 && (
        <ul className="space-y-4">
          {runs.map((r) => (
            <RunRow key={subjectKey(r.repo, r.issue, r.schedule)} run={r} workspaceUrl={data?.workspaceUrl ?? ''} />
          ))}
        </ul>
      )}
    </Panel>
  )
}

export function RunningBlock(): JSX.Element {
  return <RunsBlock id="running" title="Running runs" state="open" icon={Play} empty={{ what: 'No running runs', next: 'A run appears here once the controller starts one.' }} primary />
}

export function ParkedBlock(): JSX.Element {
  return (
    <RunsBlock
      id="parked"
      title="Parked runs"
      state="parked"
      icon={PauseCircle}
      empty={{ what: 'No parked runs', next: 'A run appears here when the usage brake or lighthouse pause stops it.' }}
      note="Stopped mid-run by the usage brake or lighthouse pause. Resumes by itself after the reset or the pause."
    />
  )
}

function DeferredBlock({
  id,
  title,
  icon,
  pick,
  empty,
  note,
  badges,
}: {
  id: string
  title: string
  icon: typeof Play
  pick: (d: { queue: DeferredView[]; night: DeferredView[] }) => DeferredView[]
  empty: { what: string; next: string }
  note: (night: string) => string
  badges: boolean
}): JSX.Element {
  const { data, error, isPending } = useRuns()
  const items = data ? pick(splitDeferred(data.deferred)) : undefined
  return (
    <Panel
      id={id}
      title={title}
      icon={icon}
      count={items?.length}
      announceCount
      error={error}
      errorText={shortErrorText}
      loading={isPending && !error}
    >
      {data && <p className="text-muted-foreground">{note(data.night)}</p>}
      {items && items.length === 0 && <EmptyState what={empty.what} next={empty.next} />}
      {items && items.length > 0 && (
        <ul className="space-y-4">
          {items.map((d) => (
            <li key={subjectKey(d.repo, d.issue, d.schedule)} className="space-y-1">
              <p>
                <RunSubject repo={d.repo} issue={d.issue} schedule={d.schedule} /> {d.title !== '' && <span>{d.title}</span>}
              </p>
              {badges && (
                <p>
                  <span className={`rounded-full ${roleClass('wait')} px-2 py-0.5 text-xs font-medium`}>{d.reason}</span>
                </p>
              )}
            </li>
          ))}
        </ul>
      )}
    </Panel>
  )
}

export function QueueBlock(): JSX.Element {
  return (
    <DeferredBlock
      id="queue"
      title="Queue"
      icon={Hourglass}
      pick={(s) => s.queue}
      empty={{ what: 'Nothing in the queue', next: 'An issue appears here when a brake holds it back.' }}
      note={() => 'Ready to start, held by a brake. The next tick with room starts it.'}
      badges
    />
  )
}

export function NightBlock(): JSX.Element {
  return (
    <DeferredBlock
      id="night"
      title="Night"
      icon={Moon}
      pick={(s) => s.night}
      empty={{ what: 'Nothing waiting for the night', next: 'An issue appears here when it is handed off to the night window.' }}
      note={(night) => {
        const begin = night.split('-')[0] ?? ''
        return begin === '' ? 'Handed off for the night window.' : `Handed off for the night window. Starts from ${begin}.`
      }}
      badges={false}
    />
  )
}

// What a waiting issue waits on: `waits on 401`, `waits on 401, 402`, `waits on PR 12`.
function waitsOn(on: string, numbers: number[]): string {
  const target = on === 'pr' ? 'PR' : 'issue'
  return numbers.length === 0 ? `waits on ${target}` : `waits on ${on === 'pr' ? 'PR ' : ''}${numbers.join(', ')}`
}

export function WaitingBlock(): JSX.Element {
  const { data, error, isPending } = useRuns()
  const items = data?.waiting
  return (
    <Panel id="waiting" title="Waiting on issue" icon={Link2} count={items?.length} announceCount error={error} errorText={shortErrorText} loading={isPending && !error}>
      {items && items.length > 0 && (
        <ul className="space-y-4">
          {items.map((w) => (
            <li key={subjectKey(w.repo, w.issue)} className="space-y-1">
              <p>
                <RunSubject repo={w.repo} issue={w.issue} /> {w.title !== '' && <span>{w.title}</span>}
              </p>
              <p>
                <span className={`rounded-full ${roleClass('wait')} px-2 py-0.5 text-xs font-medium`}>{waitsOn(w.on, w.numbers ?? [])}</span>
              </p>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  )
}
