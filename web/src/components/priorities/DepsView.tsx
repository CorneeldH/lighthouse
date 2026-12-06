import { type JSX, type MouseEvent, useMemo, useRef, useState } from 'react'
import type { GNode, NodeKey } from '@/lib/priorities/derive'
import { NO_MILESTONE_COLOR } from '@/lib/priorities/palette'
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

export function DepsView({ graph, repos, selected, colors, depsOrder }: ViewProps): JSX.Element {
  const [hover, setHover] = useState<NodeKey | null>(null)
  const [pinned, setPinned] = useState<NodeKey | null>(null)
  const pointer = useRef('mouse')

  const model = useMemo(() => {
    const all = [...graph.nodes.values()]
    const related = new Set<NodeKey>()
    for (const e of graph.edges) {
      related.add(e.from)
      related.add(e.to)
    }
    const inView = (n: GNode) => selected.has(n.repo) && !n.external
    // Dependents come from the filtered repos only; their blockers come along wherever they live.
    const edges = graph.edges.filter((e) => {
      const to = graph.nodes.get(e.to)
      return to !== undefined && inView(to)
    })
    const shown = new Set<NodeKey>(all.filter((n) => inView(n) && related.has(n.key)).map((n) => n.key))
    for (const e of edges) shown.add(e.from)
    const nodes = all.filter((n) => shown.has(n.key))
    // The blockade marking comes from the labels per axis of /api/priorities, not from the graph.
    const external = new Set(
      repos.flatMap((r) =>
        (r.issues ?? []).filter((i) => i.labels?.includes('blocked_external')).map((i) => `${r.slug}#${i.number}`),
      ),
    )
    const key = orderKey(depsOrder ?? 'crossings')
    // Waits on something outside the graph: blocked_external without an edge in the shown graph.
    const blockedExternal = all
      .filter((n) => inView(n) && !shown.has(n.key) && external.has(n.key))
      .sort((a, b) => key(a, b) || a.number - b.number)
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
  const prefix = selected.size > 1
  const pos = new Map(model.laid.nodes.map((n) => [n.key, n]))
  const depths = [...new Set(model.nodes.map((n) => n.depth))].sort((a, b) => a - b)
  const { blockedExternal } = model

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
        <p className="text-sm text-muted-foreground">No open dependencies between these issues.</p>
      ) : (
        <div data-testid="graph-scroll" className="overflow-x-auto pb-2" onClick={() => setPinned(null)}>
          <div className="relative" style={{ width: model.laid.width, height: model.laid.height + 4 }}>
            {depths.map((d) => (
              <div
                key={d}
                className="absolute top-0 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground"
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
                  ['ah', '#a3a3a3'],
                  ['ahh', 'var(--lh-navy)'],
                ].map(([id, fill]) => (
                  <marker key={id} id={id} viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto">
                    <path d="M0,1L9,5L0,9z" fill={fill} stroke="none" />
                  </marker>
                ))}
              </defs>
              {model.laid.edges.map((e) => {
                const on = chain === null || (chain.has(e.from) && chain.has(e.to))
                return (
                  <path
                    key={`${e.from}>${e.to}`}
                    data-from={e.from}
                    data-to={e.to}
                    data-dimmed={on ? 'false' : 'true'}
                    d={edgePath(e.points)}
                    fill="none"
                    stroke={chain !== null && on ? 'var(--lh-navy)' : '#c4c4c4'}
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
              const color =
                grey || !n.milestone ? NO_MILESTONE_COLOR : (colors.get(`${n.repo}#m${n.milestone.number}`) ?? NO_MILESTONE_COLOR)
              const dimmed = chain !== null && !chain.has(n.key)
              return (
                <NodeCard
                  key={n.key}
                  node={n}
                  color={color}
                  grey={grey}
                  label={prefix || grey ? `${n.repo} ${n.number}` : String(n.number)}
                  testId={`node-${n.key}`}
                  dimmed={dimmed}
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
                  onMouseEnter={() => setHover(n.key)}
                  onMouseLeave={() => setHover(null)}
                  onClick={(e) => onClick(e, n.key)}
                />
              )
            })}
          </div>
        </div>
      )}
      {blockedExternal.length > 0 && (
        <div className="border-t border-border pt-3">
          <h4 className="mb-2 text-[13px] font-semibold">Blocked external ({blockedExternal.length})</h4>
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
                  dimmed={false}
                  highlighted={false}
                  depsOrder={depsOrder}
                />
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}
