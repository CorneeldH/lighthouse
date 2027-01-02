import { type CSSProperties, type ComponentProps, type JSX, type MouseEvent, useEffect, useId, useMemo, useRef, useState } from 'react'
import { EmptyState } from '@/components/EmptyState'
import { ChevronDown, ChevronRight } from 'lucide-react'
import { type GNode, type NodeKey, depsSplit, docOfNode } from '@/lib/priorities/derive'
import { matchesHighlight } from '@/lib/priorities/highlight'
import { STATE_LABEL } from '@/lib/priorities/stateLabel'
import { NO_QUERY } from '@/lib/searchMatch'
import { type DepsInteraction, DepsGraph } from './DepsGraph'
import type { ForceOpen, ViewProps } from './types'

// The column is the chain depth over the whole graph; only the name of the first one differs.
const waitsOn = (depth: number): string => `Waits on ${depth} ${depth === 1 ? 'step' : 'steps'}`
const readyColumn = (depth: number): string => (depth === 0 ? 'Ready to go' : waitsOn(depth))
const stuckColumn = (depth: number): string => (depth === 0 ? 'Blocked external' : waitsOn(depth))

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

export function DepsView({ graph, repos, selected, colors, depsOrder, highlight, milestoneFilter, search, forceOpen }: ViewProps): JSX.Element {
  const [hover, setHover] = useState<NodeKey | null>(null)
  const [tip, setTip] = useState<Tip | null>(null)
  const tipId = useId()
  const [pinned, setPinned] = useState<NodeKey | null>(null)
  const pointer = useRef('mouse')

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
      if (escape || (!(e instanceof KeyboardEvent) && (e.target as Element).closest?.('[data-testid=graph-scroll], [data-testid=graph-scroll-blocked]'))) setPinned(null)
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
    const { ready, stuck } = depsSplit(repos, graph, selected, milestoneFilter)
    // One panel: its members in colour, and the direct blockers of each member, wherever they live
    // and whatever the filter says, as grey cards beside them.
    const panel = (list: GNode[]) => {
      const members = new Set(list.map((n) => n.key))
      const edges = graph.edges.filter((e) => members.has(e.to))
      const shown = new Set<NodeKey>(members)
      for (const e of edges) shown.add(e.from)
      return { nodes: all.filter((n) => shown.has(n.key)), edges, members }
    }
    const top = panel(ready)
    const below = panel(stuck)
    // A chain runs across both panels: the edges of the two together.
    const down = new Map<NodeKey, NodeKey[]>()
    const up = new Map<NodeKey, NodeKey[]>()
    for (const e of [...top.edges, ...below.edges]) {
      down.set(e.from, [...(down.get(e.from) ?? []), e.to])
      up.set(e.to, [...(up.get(e.to) ?? []), e.from])
    }
    return { top, below, stuckCount: stuck.length, down, up }
  }, [graph, repos, selected, milestoneFilter])

  const focus = pinned ?? hover
  const chain = useMemo(
    () => (focus === null ? null : new Set([focus, ...reach(focus, model.down), ...reach(focus, model.up)])),
    [focus, model],
  )
  // A pointed-at or pinned chain goes before the legend choice and the term; without a chain an
  // issue stays lit when both keep it.
  const isLit = (key: NodeKey): boolean => {
    if (chain !== null) return chain.has(key)
    const n = graph.nodes.get(key)
    return n === undefined || matchesHighlight(highlight, n, { q: search ?? NO_QUERY, doc: docOfNode(n) })
  }
  const prefix = selected.size > 1
  const { top, below, stuckCount } = model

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

  const interaction: DepsInteraction = {
    setHover,
    showTip,
    hideTip,
    onClick,
    onPointerDown: (e) => {
      pointer.current = e.pointerType
    },
    onPointerEnter: (e) => {
      // A real mouse takes over from a touch pin, or the pin would shadow the hover.
      if (e.pointerType !== 'touch') setPinned(null)
    },
    describedBy: (key) => (tip?.node.key === key ? tipId : undefined),
  }

  const shared = { depsOrder, colors, prefix, isLit, chain, focus, interaction }

  return (
    <div data-testid="view-deps" className="space-y-4">
      {top.nodes.length === 0 && stuckCount === 0 ? (
        <EmptyState what="No open issues in view." next="Open an issue on the forge, or widen the repo or milestone filter." />
      ) : top.nodes.length === 0 ? (
        <p className="text-muted-foreground">Nothing in view can start now.</p>
      ) : (
        <DepsGraph nodes={top.nodes} edges={top.edges} members={top.members} columnName={readyColumn} testIdPrefix="node" {...shared} />
      )}
      <BlockedExternal count={stuckCount} panel={below} shared={shared} forceOpen={forceOpen} />
      {tip && <NodeTip id={tipId} node={tip.node} color={tip.color} prefix={prefix} style={tipStyle(tip.rect)} />}
    </div>
  )
}

type GraphProps = ComponentProps<typeof DepsGraph>
type Shared = Pick<GraphProps, 'depsOrder' | 'colors' | 'prefix' | 'isLit' | 'chain' | 'focus' | 'interaction'>

// The block of stuck issues: absent without any, folded on every load, and once open the graph of
// the stuck issues with their direct blockers as grey cards. The fold state lives here alone; while
// a search hit lies in the block it is forced open, its button off, and the own fold waits.
function BlockedExternal({
  count,
  panel,
  shared,
  forceOpen,
}: {
  count: number
  panel: Pick<GraphProps, 'nodes' | 'edges' | 'members'>
  shared: Shared
  forceOpen?: ForceOpen
}): JSX.Element | null {
  const [localOpen, setLocalOpen] = useState(false)
  if (count === 0) return null
  const forced = forceOpen?.blockedExternal === true
  const open = forced || localOpen
  const Icon = open ? ChevronDown : ChevronRight
  return (
    <div className="border-t border-border pt-3">
      <h4 className="mb-2 text-compact font-semibold">
        <button
          type="button"
          aria-expanded={open}
          disabled={forced}
          className="inline-flex min-h-6 items-center gap-1 rounded hover:underline disabled:cursor-default disabled:no-underline pointer-coarse:min-h-11"
          onClick={() => setLocalOpen(!localOpen)}
        >
          {`Blocked external (${count})`}
          <Icon aria-hidden className="size-3.5" />
        </button>
      </h4>
      {open && (
        <DepsGraph
          {...panel}
          columnName={stuckColumn}
          testIdPrefix="blocked-external"
          scrollTestId="graph-scroll-blocked"
          {...shared}
        />
      )}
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
