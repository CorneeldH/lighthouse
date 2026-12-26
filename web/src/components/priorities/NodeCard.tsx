import { blockTitle } from '@/lib/priorities/blockTitle'
import type { CSSProperties, FocusEventHandler, JSX, MouseEventHandler, PointerEventHandler } from 'react'
import { issueHref } from '@/lib/issueHref'
import { HUMAN_TURN_CLASS } from '@/components/linkClass'
import { roleClass } from '@/components/role'
import type { GNode } from '@/lib/priorities/derive'
import { Block } from './Block'
import { DIMMED_CLASS } from './dimmed'
import { NODE_H, NODE_W, type DepsOrder } from './layout'

interface Props {
  node: GNode
  // Milestone colour, or NO_MILESTONE_COLOR.
  color: string
  // External card: another repo or outside the filter.
  grey: boolean
  // `nr` or `repo nr`.
  label: string
  testId: string
  dimmed: boolean
  highlighted: boolean
  // The sort order of the view; the pill shows its number. Missing counts as 'crossings'.
  depsOrder?: DepsOrder
  style?: CSSProperties
  onPointerDown?: PointerEventHandler<HTMLAnchorElement>
  onPointerEnter?: PointerEventHandler<HTMLAnchorElement>
  onMouseEnter?: MouseEventHandler<HTMLAnchorElement>
  onMouseLeave?: MouseEventHandler<HTMLAnchorElement>
  onClick?: MouseEventHandler<HTMLAnchorElement>
  onFocus?: FocusEventHandler<HTMLAnchorElement>
  onBlur?: FocusEventHandler<HTMLAnchorElement>
  // The id of the tooltip that describes this card while it is shown.
  describedBy?: string
}

// The number the pill shows for a sort order; 0 means no pill. The prio-weight is a float: the UI
// rounds it, the sort (layout.ts) keeps the exact value.
function pillValue(node: GNode, order: DepsOrder): number {
  if (order === 'prio') return Math.round(node.prioWeight)
  if (order === 'weight') return node.weight
  return node.waiting >= 2 ? node.waiting : 0
}

// One issue card: a solid milestone strip, one status block of the shape language before the
// number (none on an external card, which has a solid grey border instead).
export function NodeCard({
  node,
  color,
  grey,
  label,
  testId,
  dimmed,
  highlighted,
  depsOrder,
  style,
  onPointerDown,
  onPointerEnter,
  onMouseEnter,
  onMouseLeave,
  onClick,
  onFocus,
  onBlur,
  describedBy,
}: Props): JSX.Element {
  const pill = pillValue(node, depsOrder ?? 'crossings')
  const underlined = node.state === 'needs_session' || node.state === 'needs_action'
  return (
    <a
      href={issueHref(node.repo, node.number, node.url)}
      target="_blank"
      rel="noreferrer"
      data-testid={testId}
      data-state={node.state}
      data-external={grey ? 'true' : 'false'}
      data-dimmed={dimmed ? 'true' : 'false'}
      data-depth={node.depth}
      data-cycle={node.cycle ? 'true' : 'false'}
      className={[
        'flex items-center gap-2 overflow-hidden rounded-lg bg-surface-raised pr-2.5 text-on-surface no-underline transition-opacity',
        grey ? 'border border-outline' : '',
        dimmed ? DIMMED_CLASS : '',
        highlighted ? 'ring-2 ring-on-surface' : '',
      ].join(' ')}
      style={{
        width: NODE_W,
        height: NODE_H,
        ...style,
      }}
      onPointerDown={onPointerDown}
      onPointerEnter={onPointerEnter}
      onMouseEnter={onMouseEnter}
      onMouseLeave={onMouseLeave}
      onClick={onClick}
      onFocus={onFocus}
      onBlur={onBlur}
      aria-describedby={describedBy}
    >
      <span data-testid="card-strip" className="w-1.5 flex-none self-stretch" style={{ background: color }} />
      {!grey && <Block testId="card-status" className="size-3.5 flex-none" state={node.state} blocked={node.blocked} color={color} title={blockTitle(`${node.number} ${node.title}`, node)} />}
      <span
        data-underlined={underlined && !grey ? 'true' : undefined}
        className={`flex-none text-compact font-semibold${underlined && !grey ? ` ${HUMAN_TURN_CLASS}` : ''}`}
      >
        {label}
      </span>
      <span className="min-w-0 flex-1 truncate text-xs text-muted-foreground" title={node.title}>
        {node.title}
      </span>
      {node.cycle && <span className="flex-none text-2xs font-semibold text-muted-foreground">cycle</span>}
      {pill > 0 && (
        <span
          data-testid="card-pill"
          title={`${node.waiting} wait · weight ${node.weight} · factor ${node.factor} · prio-weight ${Math.round(node.prioWeight)}`}
          className={`flex-none rounded-full ${roleClass('neutral')} px-1.5 text-xs font-semibold`}
        >
          {pill}
        </span>
      )}
    </a>
  )
}
