import { Activity, Check, Clock, Info, Minus, Pause } from 'lucide-react'
import { type JSX, useId } from 'react'
import type { RunView } from '@/api/lighthouse'
import { formatClock, formatDuration } from '@/lib/format'
import { useNow } from '@/lib/now'
import { roleClass } from './role'
import { RunSubject } from './RunSubject'
import { WorkspaceLink } from './WorkspaceLink'

const DONE_TITLE = 'Claude finished its turn; the next tick decides: handoff, done, question or returned'

const badge = 'inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium'

// The tick writes "" when it could not measure the session of a run.
function StandBadge({ stand }: { stand: string }): JSX.Element {
  switch (stand) {
    case 'working':
      return (
        <span className={`${badge} ${roleClass('neutral')}`}>
          <Activity aria-hidden className="size-3" />
          working
        </span>
      )
    case 'done':
      return (
        <span className={`${badge} ${roleClass('done')}`} title={DONE_TITLE}>
          <Check aria-hidden className="size-3" />
          done · next tick decides
        </span>
      )
    case 'waiting':
      return (
        <span className={`${badge} ${roleClass('wait')}`}>
          <Pause aria-hidden className="size-3" />
          waiting
        </span>
      )
    default:
      return (
        <span className={`${badge} ${roleClass('neutral')}`}>
          <Minus aria-hidden className="size-3" />
          not measured
        </span>
      )
  }
}

type Segment = 'done' | 'build' | 'review' | 'final' | 'pending'

// One meter, no meaning per step: finished = done-mark, the current step = on-surface-variant,
// still to do = the track. The step name is in the title of the meter (UI-04).
const segmentClass: Record<Segment, string> = {
  done: 'bg-done-mark',
  build: 'bg-on-surface-variant',
  review: 'bg-on-surface-variant',
  final: 'bg-on-surface-variant',
  pending: 'bg-surface-container-high',
}

function segments(run: RunView, finalReview: boolean): Segment[] {
  return Array.from({ length: run.tasks }, (_, i): Segment => {
    if (finalReview) return 'final'
    const n = i + 1
    if (n < run.task) return 'done'
    if (n === run.task) return run.step === 'review' ? 'review' : 'build'
    return 'pending'
  })
}

function Progress({ run }: { run: RunView }): JSX.Element | null {
  if (run.tasks <= 0) {
    return run.phase === '' ? null : <span>{run.phase}</span>
  }
  const finalReview = run.step === 'final-review'
  const label = finalReview ? 'final review' : `task ${run.task} of ${run.tasks} · ${run.step === 'review' ? 'review' : 'build'}`
  return (
    <span className="inline-flex items-center gap-2" role="img" title={label} aria-label={label}>
      <span>{finalReview ? `${run.tasks}/${run.tasks}` : `${run.task}/${run.tasks}`}</span>
      <span aria-hidden className="inline-flex gap-0.5">
        {segments(run, finalReview).map((s, i) => (
          <span key={i} data-segment={s} className={`h-2 w-3 rounded-sm ${segmentClass[s]}`} />
        ))}
      </span>
    </span>
  )
}

export function RunRow({ run, workspaceUrl }: { run: RunView; workspaceUrl: string }): JSX.Element {
  const now = useNow()
  const tipId = useId()
  const started = formatClock(run.started_at)
  return (
    <li className="relative space-y-1">
      <p>
        <RunSubject repo={run.repo} issue={run.issue} schedule={run.schedule} /> {run.title !== '' && (
          <span title={run.title} className="inline-block max-w-full truncate align-bottom">
            {run.title}
          </span>
        )}
      </p>
      <p className="flex flex-wrap items-center gap-x-4 gap-y-1">
        <StandBadge stand={run.stand} />
        <Progress run={run} />
        <span className="inline-flex items-center gap-1" title={`running since ${started}`}>
          <Clock aria-hidden className="size-3.5" />
          {formatDuration(Math.max(0, (now - Date.parse(run.started_at)) / 1000))}
        </span>
        {run.pr_at && <span>PR open since {formatClock(run.pr_at)}</span>}
        <WorkspaceLink id={run.workspace_id} forgeUrl={workspaceUrl} />
        <span className="group inline-flex">
          <button type="button" aria-label="Run details" aria-describedby={tipId} className="inline-flex size-6 items-center justify-center rounded-full pointer-coarse:size-11">
            <Info aria-hidden className="size-4" />
          </button>
          <span
            id={tipId}
            role="tooltip"
            className="invisible absolute left-0 top-full z-10 mt-1 w-max max-w-[min(20rem,100%)] space-y-0.5 rounded-md border bg-surface-container-high p-2 text-xs group-hover:visible group-focus-within:visible"
          >
            <span className="block">
              command <code>{run.command}</code>
            </span>
            <span className="block">trigger {run.trigger}</span>
            <span className="block">profile {run.profile}</span>
            <span className="block">started {started}</span>
          </span>
        </span>
      </p>
    </li>
  )
}
