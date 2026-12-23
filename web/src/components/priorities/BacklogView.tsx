import type { JSX } from 'react'
import { EmptyState } from '@/components/EmptyState'
import { issueHref } from '@/lib/issueHref'
import { cn } from '@/lib/utils'
import { HUMAN_TURN_CLASS, LINK_CLASS } from '@/components/linkClass'
import { roleClass } from '@/components/role'
import { MilestoneTitle } from './MilestoneTitle'
import { withoutMilestone, type UnassignedRow } from '@/lib/priorities/derive'
import { NO_MILESTONE_COLOR } from '@/lib/priorities/palette'
import { matchesHighlight } from '@/lib/priorities/highlight'
import { Block } from './Block'
import { DIMMED_CLASS } from './dimmed'
import type { ViewProps } from './types'

function relationText(row: UnassignedRow): string | null {
  if (row.relation === null) return null
  return row.relation === 'blocks' ? `blocks ${row.relatedNumber}` : `waits on ${row.relatedNumber}`
}

function Row({ row, colors, dimmed }: { row: UnassignedRow; colors: ViewProps['colors']; dimmed: boolean }): JSX.Element {
  const { node } = row
  const relation = relationText(row)
  const underlined = node.state === 'needs_session' || node.state === 'needs_action'
  // A closed milestone keeps its colour; the rest is grey.
  const color = node.milestone ? (colors.get(`${node.repo}#m${node.milestone.number}`) ?? NO_MILESTONE_COLOR) : NO_MILESTONE_COLOR
  return (
    <li
      data-testid="backlog-row"
      data-number={node.number}
      data-dimmed={dimmed}
      className={cn('flex items-center gap-3 rounded-lg bg-surface-raised px-4 py-2.5', dimmed && DIMMED_CLASS)}
    >
      <Block
        testId="backlog-status"
        className="size-3.5 flex-none"
        state={node.state}
        blocked={node.blocked}
        color={color}
        title={node.title}
      />
      <a
        data-underlined={underlined ? 'true' : undefined}
        href={issueHref(node.repo, node.number, node.url)}
        target="_blank"
        rel="noreferrer"
        className={cn('shrink-0 font-semibold', LINK_CLASS, underlined && HUMAN_TURN_CLASS)}
      >
        {node.number}
      </a>
      <span className="min-w-0 flex-1 truncate">{node.title}</span>
      {row.closedMilestone !== null && (
        <span className="shrink-0 text-xs text-muted-foreground"><MilestoneTitle title={row.closedMilestone.title} url={row.closedMilestone.url} /> · closed</span>
      )}
      {relation !== null && (
        <span
          className={`shrink-0 rounded-full ${roleClass('neutral')} px-2 py-0.5 text-xs font-semibold`}
        >
          {relation}
        </span>
      )}
    </li>
  )
}

export function BacklogView({ graph, repos, selected, colors, highlight }: ViewProps): JSX.Element {
  const rows = withoutMilestone(repos, graph).filter((r) => selected.has(r.node.repo))
  return (
    <div data-testid="view-backlog" className="w-full">
      {rows.length === 0 ? (
        <EmptyState what="No open issues in the backlog." next="An issue without a milestone appears here; clear the repo filter if you expected one." />
      ) : (
        <ul className="flex flex-col gap-2">
          {rows.map((row) => (
            <Row key={row.node.key} row={row} colors={colors} dimmed={!matchesHighlight(highlight, row.node)} />
          ))}
        </ul>
      )}
    </div>
  )
}
