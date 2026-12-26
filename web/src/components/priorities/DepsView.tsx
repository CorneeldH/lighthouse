import { type CSSProperties, type JSX, type MouseEvent, useEffect, useId, useMemo, useRef, useState } from 'react'
import { EmptyState } from '@/components/EmptyState'
import { type GNode, type NodeKey, depsInView } from '@/lib/priorities/derive'
import { NO_MILESTONE_COLOR } from '@/lib/priorities/palette'
import { matchesHighlight } from '@/lib/priorities/highlight'
import { STATE_LABEL } from '@/lib/priorities/stateLabel'
import { COL_GAP, NODE_W, edgePath, layoutGraph, orderKey } from './layout'
import { NodeCard } from './NodeCard'
import type { ViewProps } from './types'

const columnName = (depth: number): string =>
  depth === 0 ? 'Can start now' : `Waits on ${depth} ${depth === 1 ? 'step' : 'steps'}`

// Every node reachable over the edges in one direction, the start node excluded.
function reach(start: NodeKey, next: Map<NodeKey, NodeKey[]>): Set<NodeKey> {
  const seen = new Set<NodeKey>()
  const todo = [start]
  while (todo.length > 0) {
    for (const w of next.get(todo.pop() as NodeKey) ?? []) {
      if (!seen.has(w)) {
        seen.add(w)
        todo.push(w)
      }
    }
  }
  return seen
}

// Gap between a card and its tooltip, the widest the tooltip gets, the margin it keeps to the
// viewport edge, and the height it is assumed to need when choosing between below and above.
const TIP_GAP = 4
const TIP_W = 320
const TIP_MARGIN = 8
const TIP_H = 96

// The card a tooltip belongs to, with its colour and where the card is on screen.
interface Tip {
  node: GNode
  color: string
  rect: DOMRect
}

// The tooltip is fixed to the viewport, so the scrolling graph never clips it: below the card when
// it fits, above it otherwise, and shifted left so it stays on screen.
function tipStyle(rect: DOMRect): CSSProperties {
  const vw = window.innerWidth
  const vh = window.innerHeight
  const maxWidth = Math.min(TIP_W, vw - 2 * TIP_MARGIN)
  const left = Math.max(TIP_MARGIN, Math.min(rect.left, vw - maxWidth - TIP_MARGIN))
  const below = rect.bottom + TIP_GAP + TIP_H <= vh || rect.top < vh - rect.bottom
  return below ? { left, top: rect.bottom + TIP_GAP, maxWidth } : { left, bottom: vh - rect.top + TIP_GAP, maxWidth }
}

export function DepsView({ graph, repos, selected, colors, depsOrder, highlight }: ViewProps): JSX.Element {
  const [hover, setHover] = useState<NodeKey | null>(null)
  const [tip, setTip] = useState<Tip | null>(null)
  const tipId = useId()
  const [pinned, setPinned] = useState<NodeKey | null>(null)
  const pointer = useRef('mouse')
  const scroll = useRef<HTMLDivElement>(null)

  // A click on the graph background or Escape drops the touch pin; Escape also closes the tooltip
  // of a hovered or focused card (WCAG 1.4.13). A node click stops propagation, so it never
  // reaches this listener. An Escape that closes something here is marked as handled, so the legend
  // choice only goes with the next one.
  const engaged = pinned !== null || hover !== null || tip !== null
  useEffect(() => {
    const unpin = (e: Event) => {
      const escape = e instanceof KeyboardEvent && e.key === 'Escape'
      if (escape) {
        if (engaged) e.preventDefault()
        setHover(null)
        setTip(null)
      }
      if (escape || (!(e instanceof KeyboardEvent) && scroll.current?.contains(e.target as Node))) setPinned(null)
    }
    // A fixed tooltip would stay behind while its card scrolls away.
    const drop = () => setTip(null)
    document.addEventListener('click', unpin)
    document.addEventListener('keydown', unpin)
    window.addEventListener('scroll', drop, true)
    return () => {
      document.removeEventListener('click', unpin)
      document.removeEventListener('keydown', unpin)
      window.removeEventListener('scroll', drop, true)
    }
  }, [engaged])

  const model = useMemo(() => {
    const all = [...graph.nodes.values()]
    const { related, blockedExternal: waiting } = depsInView(repos, graph, selected)
    const inView = new Set(related.map((n) => n.key))
    // Dependents come from the filtered repos only; their blockers come along wherever they live.
    const edges = graph.edges.filter((e) => inView.has(e.to))
    const shown = new Set<NodeKey>(inView)
    for (const e of edges) shown.add(e.from)
    const nodes = all.filter((n) => shown.has(n.key))
    const key = orderKey(depsOrder ?? 'crossings')
    const blockedExternal = [...waiting].sort((a, b) => key(a, b) || a.number - b.number)
    const down = new Map<NodeKey, NodeKey[]>()
    const up = new Map<NodeKey, NodeKey[]>()
    for (const e of edges) {
      down.set(e.from, [...(down.get(e.from) ?? []), e.to])
      up.set(e.to, [...(up.get(e.to) ?? []), e.from])
    }
    return { nodes, edges, blockedExternal, down, up, laid: layoutGraph(nodes, edges, depsOrder) }
  }, [graph, repos, selected, depsOrder])

  const focus = pinned ?? hover
  const chain = useMemo(
    () => (focus === null ? null : new Set([focus, ...reach(focus, model.down), ...reach(focus, model.up)])),
    [focus, model],
  )
  // A pointed-at or pinned chain goes before the legend choice; without a chain the choice counts.
  const isLit = (key: NodeKey): boolean => {
    if (chain !== null) return chain.has(key)
    const n = graph.nodes.get(key)
    return n === undefined || matchesHighlight(highlight, n)
  }
  const prefix = selected.size > 1
  const pos = new Map(model.laid.nodes.map((n) => [n.key, n]))
  const depths = [...new Set(model.nodes.map((n) => n.depth))].sort((a, b) => a - b)
  const { blockedExternal } = model

  const colorOf = (n: (typeof model.nodes)[number]): string => {
    const grey = n.external || !selected.has(n.repo)
    return grey || !n.milestone ? NO_MILESTONE_COLOR : (colors.get(`${n.repo}#m${n.milestone.number}`) ?? NO_MILESTONE_COLOR)
  }
  const showTip = (node: GNode, color: string) => (e: { currentTarget: Element }) =>
    setTip({ node, color, rect: e.currentTarget.getBoundingClientRect() })
  const hideTip = () => setTip(null)

  const onClick = (e: MouseEvent, key: NodeKey) => {
    e.stopPropagation()
    // Touch: the first tap lights the chain, the second opens the issue.
    if (pointer.current === 'touch' && pinned !== key) {
      e.preventDefault()
      setPinned(key)
    }
  }

  return (
    <div data-testid="view-deps" className="space-y-4">
      {model.nodes.length === 0 ? (
        <EmptyState what="No open dependencies between these issues." next="Mark an issue as blocked by another on the forge and the link appears here." />
      ) : (
        <div ref={scroll} data-testid="graph-scroll" className="overflow-x-auto pb-2">
          <div className="relative" style={{ width: model.laid.width, height: model.laid.height + 4 }}>
            {depths.map((d) => (
              <div
                key={d}
                className="absolute top-0 text-xs font-semibold uppercase tracking-wider text-muted-foreground"
                style={{ left: d * (NODE_W + COL_GAP) }}
              >
                {columnName(d)}
              </div>
            ))}
            <svg
              className="pointer-events-none absolute inset-0 overflow-visible"
              width={model.laid.width}
              height={model.laid.height + 4}
              aria-hidden="true"
            >
              <defs>
                {[
                  ['ah', 'var(--outline)'],
                  ['ahh', 'var(--on-surface)'],
                ].map(([id, fill]) => (
                  <marker key={id} id={id} viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">
                    <path d="M0,1L9,5L0,9z" fill={fill} stroke="none" />
                  </marker>
                ))}
              </defs>
              {model.laid.edges.map((e) => {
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
                    markerEnd={chain !== null && on ? 'url(#ahh)' : 'url(#ah)'}
                  />
                )
              })}
            </svg>
            {model.nodes.map((n) => {
              const p = pos.get(n.key)
              if (!p) return null
              const grey = n.external || !selected.has(n.repo)
              const color = colorOf(n)
              return (
                <NodeCard
                  key={n.key}
                  node={n}
                  color={color}
                  grey={grey}
                  label={prefix || grey ? `${n.repo} ${n.number}` : String(n.number)}
                  testId={`node-${n.key}`}
                  dimmed={!isLit(n.key)}
                  highlighted={chain?.has(n.key) === true && n.key !== focus}
                  depsOrder={depsOrder}
                  style={{ position: 'absolute', left: p.x, top: p.y }}
                  onPointerDown={(e) => {
                    pointer.current = e.pointerType
                  }}
                  onPointerEnter={(e) => {
                    // A real mouse takes over from a touch pin, or the pin would shadow the hover.
                    if (e.pointerType !== 'touch') setPinned(null)
                  }}
                  onMouseEnter={(e) => {
                    setHover(n.key)
                    showTip(n, color)(e)
                  }}
                  onMouseLeave={() => {
                    setHover(null)
                    hideTip()
                  }}
                  onFocus={(e) => {
                    setHover(n.key)
                    showTip(n, color)(e)
                  }}
                  onBlur={() => {
                    setHover(null)
                    hideTip()
                  }}
                  describedBy={tip?.node.key === n.key ? tipId : undefined}
                  onClick={(e) => onClick(e, n.key)}
                />
              )
            })}
          </div>
        </div>
      )}
      {blockedExternal.length > 0 && (
        <div className="border-t border-border pt-3">
          <h4 className="mb-2 text-compact font-semibold">Blocked external ({blockedExternal.length})</h4>
          <div className="grid gap-2.5" style={{ gridTemplateColumns: `repeat(auto-fill, ${NODE_W}px)` }}>
            {blockedExternal.map((n) => {
              const color = n.milestone ? (colors.get(`${n.repo}#m${n.milestone.number}`) ?? NO_MILESTONE_COLOR) : NO_MILESTONE_COLOR
              return (
                <NodeCard
                  key={n.key}
                  node={n}
                  color={color}
                  grey={false}
                  label={prefix ? `${n.repo} ${n.number}` : String(n.number)}
                  testId={`blocked-external-${n.key}`}
                  dimmed={!matchesHighlight(highlight, n)}
                  highlighted={false}
                  depsOrder={depsOrder}
                  onMouseEnter={showTip(n, color)}
                  onMouseLeave={hideTip}
                  onFocus={showTip(n, color)}
                  onBlur={hideTip}
                  describedBy={tip?.node.key === n.key ? tipId : undefined}
                />
              )
            })}
          </div>
        </div>
      )}
      {tip && <NodeTip id={tipId} node={tip.node} color={tip.color} prefix={prefix} style={tipStyle(tip.rect)} />}
    </div>
  )
}

// What a card does not fit: the full title, the milestone by name (the colour of the strip) and the
// state in words. Shown while the pointer is on the card or the card has focus.
function NodeTip({
  id,
  node,
  color,
  prefix,
  style,
}: {
  id: string
  node: GNode
  color: string
  prefix: boolean
  style: CSSProperties
}): JSX.Element {
  // An external placeholder has no known state, so it names none.
  const facts = [node.external ? '' : STATE_LABEL[node.state], node.waits ?? '', node.waiting > 0 ? `${node.waiting} waiting` : '', node.cycle ? 'cycle' : '']
  return (
    <div
      id={id}
      role="tooltip"
      data-testid="deps-tip"
      className="pointer-events-none fixed z-10 w-max space-y-1 rounded-md border border-outline bg-surface-container-high p-2 text-xs text-on-surface"
      style={style}
    >
      <p className="font-semibold">
        {node.repo} {node.number} · {node.title}
      </p>
      <p className="flex items-center gap-1.5">
        <i aria-hidden className="inline-block size-2.5 flex-none rounded-sm" style={{ background: color }} />
        {node.milestone ? (prefix ? `${node.repo} · ${node.milestone.title}` : node.milestone.title) : 'Without milestone'}
      </p>
      <p className="text-on-surface-variant">{facts.filter((f) => f !== '').join(' · ')}</p>
    </div>
  )
}
