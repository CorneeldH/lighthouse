import { blockTitle } from '@/lib/priorities/blockTitle'
import { useState, type JSX } from 'react'
import { milestoneKey, statusBoard, type IssueStateName, type StatusCard } from '@/lib/priorities/derive'
import { cn } from '@/lib/utils'
import { HUMAN_TURN_CLASS, LINK_CLASS } from '@/components/linkClass'
import { roleClass } from '@/components/role'
import { NO_MILESTONE_COLOR } from '@/lib/priorities/palette'
import { issueHref } from '@/lib/issueHref'
import { STATE_LABEL } from '@/lib/priorities/stateLabel'
import { matchesHighlight } from '@/lib/priorities/highlight'
import { Block } from './Block'
import { DIMMED_CLASS } from './dimmed'
import type { ViewProps } from './types'

const HEADINGS = STATE_LABEL

// A human is at turn: the number is underlined.
const UNDERLINED: ReadonlySet<IssueStateName> = new Set(['needs_session', 'needs_action'])
const DONE_LIMIT = 5

function Card({ card, colors, dimmed }: { card: StatusCard; colors: ViewProps['colors']; dimmed: boolean }): JSX.Element {
  const underlined = UNDERLINED.has(card.state)
  const color = card.milestone
    ? (colors.get(milestoneKey(card.repo, card.milestone.number)) ?? NO_MILESTONE_COLOR)
    : NO_MILESTONE_COLOR
  return (
    <li
      data-testid="status-card"
      data-number={card.number}
      data-dimmed={dimmed}
      className={cn('flex items-stretch overflow-hidden rounded-lg bg-surface-raised', dimmed && DIMMED_CLASS)}
    >
      <span data-testid="status-stripe" className="w-1.5 flex-none" style={{ background: color }} />
      <div className="flex min-w-0 flex-1 flex-col gap-1 px-3 py-2">
        <div className="flex items-center gap-2">
          <Block
            className="size-3.5 flex-none"
            state={card.state}
            blocked={card.blocked}
            color={color}
            title={blockTitle(`${card.number} ${card.title}`, card)}
          />
          <a
            data-underlined={underlined ? 'true' : undefined}
            href={issueHref(card.repo, card.number, card.url)}
            target="_blank"
            rel="noreferrer"
            className={cn('shrink-0 font-semibold', LINK_CLASS, underlined && HUMAN_TURN_CLASS)}
          >
            {card.number}
          </a>
          {card.runner !== null && (
            <span data-testid="status-runner" className="ml-auto shrink-0 text-xs text-muted-foreground">
              {card.runner}
            </span>
          )}
        </div>
        <span title={card.title} className="min-w-0 truncate text-sm">{card.title}</span>
        {card.waits !== null && (
          <span
            data-testid="status-waits"
            className={`self-start rounded-full ${roleClass('neutral')} px-2 py-0.5 text-xs font-semibold`}
          >
            {card.waits}
          </span>
        )}
      </div>
    </li>
  )
}

export function StatusView({ graph, repos, selected, colors, milestoneFilter, waitFilter, highlight }: ViewProps): JSX.Element {
  const [expanded, setExpanded] = useState(false)
  const { columns } = statusBoard(
    repos.filter((r) => selected.has(r.slug)),
    graph,
    milestoneFilter ?? null,
    waitFilter ?? null,
  )
  return (
    <div data-testid="view-status" className="flex w-full items-start gap-3 overflow-x-auto pb-2">
      {columns.map(({ state, cards }) => {
        const collapsible = state === 'done' && cards.length > DONE_LIMIT
        const shown = collapsible && !expanded ? cards.slice(0, DONE_LIMIT) : cards
        return (
          <section
            key={state}
            data-testid={`status-column-${state}`}
            className="flex min-w-40 flex-1 basis-0 flex-col gap-2"
          >
            <h3 className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              <Block
                testId="status-block"
                className="size-3.5 flex-none"
                state={state}
                color={NO_MILESTONE_COLOR}
                title={HEADINGS[state]}
              />
              <span
                data-underlined={UNDERLINED.has(state) ? 'true' : undefined}
                className={UNDERLINED.has(state) ? HUMAN_TURN_CLASS : undefined}
              >
                {HEADINGS[state]}
              </span>
              <span data-testid={`status-count-${state}`} className="ml-auto">
                {cards.length}
              </span>
            </h3>
            {cards.length === 0 ? (
              <p data-testid="status-empty" className="text-sm text-muted-foreground">
                No issues. Move one here by setting its status on the board.
              </p>
            ) : (
              <ul className="flex flex-col gap-2">
                {shown.map((card) => (
                  <Card key={card.key} card={card} colors={colors} dimmed={!matchesHighlight(highlight, card)} />
                ))}
              </ul>
            )}
            {collapsible && (
              <button
                type="button"
                data-testid="status-more"
                aria-expanded={expanded}
                onClick={() => setExpanded((e) => !e)}
                className={`self-start text-xs ${LINK_CLASS}`}
              >
                {expanded ? 'show less' : `+ ${cards.length - DONE_LIMIT} more`}
              </button>
            )}
          </section>
        )
      })}
    </div>
  )
}
