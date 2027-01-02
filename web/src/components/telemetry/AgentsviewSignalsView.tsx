import type { JSX } from 'react'
import type { AgentsviewSession } from '@/api/lighthouse'
import type { TelemetryFilter } from '@/lib/api'
import { useTelemetryCoverage } from '@/lib/queries'

// The friction kinds collect writes, in its order, with their column heads.
const FRICTION_COLUMNS: { kind: string; label: string }[] = [
  { kind: 'tool_failure', label: 'Tool failures' },
  { kind: 'tool_retry', label: 'Tool retries' },
  { kind: 'edit_churn', label: 'Edit churn' },
  { kind: 'compaction', label: 'Compactions' },
  { kind: 'mid_task_compaction', label: 'Mid-task compactions' },
  { kind: 'failure_streak', label: 'Failure streak' },
]

// The grade and the counts are heuristics of agentsview, not a measurement of lighthouse.
const ORIGIN_TEXT = 'agentsview, heuristiek'

const TITLE = 'Sessions with agentsview signals'

// Every cell keeps a gap, so a right-aligned count never runs into the text beside it.
const CELL = 'px-2 py-1'
const NUM = `${CELL} text-right tabular-nums`

function frictionCell(s: AgentsviewSession, kind: string): string {
  const c = (s.friction ?? []).find((f) => f.kind === kind)
  return c === undefined ? 'not measured' : String(c.n)
}

// The session signals of agentsview from the coverage report; nothing at all without any.
export function AgentsviewSignalsView({ filter }: { filter: TelemetryFilter }): JSX.Element | null {
  const sessions = useTelemetryCoverage(filter).data?.agentsview_sessions ?? []
  if (sessions.length === 0) return null
  return (
    <section aria-label={TITLE} className="space-y-2">
      <h3 className="font-semibold">{TITLE}</h3>
      {/* A data table scrolls inside its own box at a narrow width (WCAG 1.4.10), focusable since it holds no control. */}
      <div role="region" aria-label={`${TITLE} table`} tabIndex={0} className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left">
              <th scope="col" className={CELL}>Repo</th>
              <th scope="col" className={CELL}>Session</th>
              <th scope="col" className={CELL}>Harness</th>
              <th scope="col" className={CELL}>Grade</th>
              {FRICTION_COLUMNS.map((c) => (
                <th key={c.kind} scope="col" className={NUM}>
                  {c.label}
                </th>
              ))}
              <th scope="col" className={CELL}>Origin</th>
            </tr>
          </thead>
          <tbody>
            {sessions.map((s) => (
              <tr key={`${s.repo}/${s.harness}/${s.session}`} className="border-t border-outline-variant">
                <td className={`${CELL} whitespace-nowrap`}>{s.repo}</td>
                <td className={`${CELL} max-w-48 truncate`} title={s.session}>
                  {s.session}
                </td>
                <td className={CELL}>{s.harness}</td>
                <td className={CELL}>{s.grade}</td>
                {FRICTION_COLUMNS.map((c) => (
                  <td key={c.kind} className={NUM}>
                    {frictionCell(s, c.kind)}
                  </td>
                ))}
                <td className={`${CELL} whitespace-nowrap text-muted-foreground`}>{ORIGIN_TEXT}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
}
