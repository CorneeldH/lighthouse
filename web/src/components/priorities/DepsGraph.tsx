import { type JSX, type PointerEvent, useId, useMemo } from 'react'
import type { MouseEvent } from 'react'
import type { GNode, Graph, NodeKey } from '@/lib/priorities/derive'
import { NO_MILESTONE_COLOR } from '@/lib/priorities/palette'
import { COL_GAP, type DepsOrder, NODE_W, edgePath, layoutGraph } from './layout'
import { NodeCard } from './NodeCard'

type Edge = Graph['edges'][number]

// The handlers every panel shares: the hover, tooltip and touch-pin state lives in the parent.
export interface DepsInteraction {
  setHover: (key: NodeKey | null) => void
  showTip: (node: GNode, color: string) => (e: { currentTarget: Element }) => void
  hideTip: () => void
  onClick: (e: MouseEvent, key: NodeKey) => void
  onPointerDown: (e: PointerEvent) => void
  onPointerEnter: (e: PointerEvent) => void
  describedBy: (key: NodeKey) => string | undefined
}

interface Props {
  nodes: GNode[]
  edges: Edge[]
  // The nodes drawn in colour; every other node is grey.
  members: ReadonlySet<NodeKey>
  columnName: (depth: number) => string
  testIdPrefix: 'node' | 'blocked-external'
  scrollTestId?: string
  depsOrder?: DepsOrder
  colors: Map<string, string>
  prefix: boolean
  isLit: (key: NodeKey) => boolean
  chain: ReadonlySet<NodeKey> | null
  focus: NodeKey | null
  interaction: DepsInteraction
}

// One scrolling dependency graph: column headings, the edge lines and the node cards.
export function DepsGraph({
  nodes,
  edges,
  members,
  columnName,
  testIdPrefix,
  scrollTestId = 'graph-scroll',
  depsOrder,
  colors,
  prefix,
  isLit,
  chain,
  focus,
  interaction,
}: Props): JSX.Element {
  // Two panels on one page must not share marker ids, or one SVG redefines the other's arrowheads.
  const markerBase = useId()
  const arrow = `${markerBase}-ah`
  const arrowLit = `${markerBase}-ahh`
  const laid = useMemo(() => layoutGraph(nodes, edges, depsOrder), [nodes, edges, depsOrder])
  const pos = new Map(laid.nodes.map((n) => [n.key, n]))
  const depths = [...new Set(nodes.map((n) => n.depth))].sort((a, b) => a - b)

  return (
    <div data-testid={scrollTestId} className="overflow-x-auto pb-2">
      <div className="relative" style={{ width: laid.width, height: laid.height + 4 }}>
        {depths.map((d) => (
          <div
            key={d}
            className="absolute top-0 text-xs font-semibold uppercase tracking-wider text-muted-foreground"
            style={{ left: d * (NODE_W + COL_GAP) }}
          >
            {columnName(d)}
          </div>
        ))}
        <svg className="pointer-events-none absolute inset-0 overflow-visible" width={laid.width} height={laid.height + 4} aria-hidden="true">
          <defs>
            {[
              [arrow, 'var(--outline)'],
              [arrowLit, 'var(--on-surface)'],
            ].map(([id, fill]) => (
              <marker key={id} id={id} viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">
                <path d="M0,1L9,5L0,9z" fill={fill} stroke="none" />
              </marker>
            ))}
          </defs>
          {laid.edges.map((e) => {
            const on = isLit(e.from) && isLit(e.to)
            return (
              <path
                key={`${e.from}>${e.to}`}
                data-from={e.from}
                data-to={e.to}
                data-dimmed={on ? 'false' : 'true'}
                d={edgePath(e.points)}
                fill="none"
                stroke={chain !== null && on ? 'var(--on-surface)' : 'var(--outline)'}
                strokeWidth={chain !== null && on ? 2.2 : 1.6}
                opacity={on ? 1 : 0.15}
                markerEnd={chain !== null && on ? `url(#${arrowLit})` : `url(#${arrow})`}
              />
            )
          })}
        </svg>
        {nodes.map((n) => {
          const p = pos.get(n.key)
          if (!p) return null
          const grey = !members.has(n.key)
          const color = grey || !n.milestone ? NO_MILESTONE_COLOR : (colors.get(`${n.repo}#m${n.milestone.number}`) ?? NO_MILESTONE_COLOR)
          return (
            <NodeCard
              key={n.key}
              node={n}
              color={color}
              grey={grey}
              label={prefix || grey ? `${n.repo} ${n.number}` : String(n.number)}
              testId={`${testIdPrefix}-${n.key}`}
              dimmed={!isLit(n.key)}
              highlighted={chain?.has(n.key) === true && n.key !== focus}
              depsOrder={depsOrder}
              style={{ position: 'absolute', left: p.x, top: p.y }}
              onPointerDown={interaction.onPointerDown}
              onPointerEnter={interaction.onPointerEnter}
              onMouseEnter={(e) => {
                interaction.setHover(n.key)
                interaction.showTip(n, color)(e)
              }}
              onMouseLeave={() => {
                interaction.setHover(null)
                interaction.hideTip()
              }}
              onFocus={(e) => {
                interaction.setHover(n.key)
                interaction.showTip(n, color)(e)
              }}
              onBlur={() => {
                interaction.setHover(null)
                interaction.hideTip()
              }}
              describedBy={interaction.describedBy(n.key)}
              onClick={(e) => interaction.onClick(e, n.key)}
            />
          )
        })}
      </div>
    </div>
  )
}
