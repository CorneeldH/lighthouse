import type { Issue, MilestoneRef, Repo, Run, Wait, Waiting } from '../../api/lighthouse'
import { parseRank } from './rank'
import { hasQuery, isNumberHit, matchesSearch } from '../searchMatch'
import type { SearchDoc, SearchQuery } from '../searchMatch'

export type NodeKey = string

export interface GNode {
  key: NodeKey
  repo: string
  number: number
  title: string
  url: string
  milestone: MilestoneRef | null
  // Label names as the forge shows them (the search matches on these).
  label_names: string[]
  external: boolean
  active: boolean
  // The issue lies with the controller: Status Controller, a live run or a place in `waiting`.
  controller: boolean
  runner: 'controller' | 'interactive' | null
  state: IssueStateName
  blocked: boolean
  // The kind of blockade, raw.
  blockedIssue: boolean
  blockedExternal: boolean
  // What the blockade waits on, as in StatusCard; 'none' and null without one.
  wait: WaitKind
  waits: string | null
  // A blocked_external with a valid wait marker (the server sends `wait` only then).
  dated: boolean
  // The form of that marker; null without one.
  waitForm: WaitForm | null
  uphill: boolean
  depth: number
  waiting: number
  // Sum over every issue that waits on this one, directly or through others, of 2^(k-1) with k the
  // longest distance in steps (a cycle is one group). Computed locally.
  weight: number
  // Straight from the API (issue.factor, issue.prio_weight); 0 for external nodes.
  factor: number
  prioWeight: number
  cycle: boolean
  component: number
}

export interface Graph {
  nodes: Map<NodeKey, GNode>
  // from = blocker, to = blocked issue
  edges: Array<{ from: NodeKey; to: NodeKey }>
}

const UPHILL_PHASES = new Set([
  'brainstorming',
  'start-issue',
  'spec-review',
  'writing-plans',
  'plan-review',
])

const keyOf = (repo: string, nr: number): NodeKey => `${repo}#${nr}`

function liveRun(runs: Run[], repo: string, nr: number): Run | undefined {
  return runs.find(
    (r) => r.repo === repo && r.issue === nr && (r.state === 'open' || r.state === 'parked'),
  )
}

export type IssueStateName = 'done' | 'needs_session' | 'needs_action' | 'active' | 'ready'

// The state of an open issue and whether a blockade lies on it: the first row that fits (same
// rows as issuestate.Of in Go); a done issue is never in `issues`. A blockade is a blocked_*
// label or an open blocker; on needs_action (open question or label) only the label counts.
export function issueState(
  issue: Issue,
  runs: Run[],
  repo: string,
  waiting: Set<number>,
  openPr: boolean,
): { state: IssueStateName; blocked: boolean; controller: boolean } {
  const labels = issue.labels ?? []
  const blockLabel = labels.includes('blocked_issue') || labels.includes('blocked_external')
  const blocked = blockLabel || (issue.blocked_by?.length ?? 0) > 0
  const run = liveRun(runs, repo, issue.number) !== undefined
  const controller = run || issue.status === 'Controller' || waiting.has(issue.number)
  if (issue.open_question) return { state: 'needs_action', blocked: blockLabel, controller: false }
  if (labels.includes('needs_session')) return { state: 'needs_session', blocked, controller: false }
  if (labels.includes('needs_action')) return { state: 'needs_action', blocked: blockLabel, controller: false }
  if (
    run ||
    (issue.status === 'Controller' && openPr && !blocked) ||
    (issue.status === 'In progress' && !blocked)
  ) {
    return { state: 'active', blocked, controller }
  }
  return { state: 'ready', blocked, controller }
}

export function isUphill(run: Run | undefined): boolean {
  return run !== undefined && UPHILL_PHASES.has(run.phase)
}

// Tarjan: pops the component rooted at v off the stack and labels each member with id.
function popComponent(
  stack: number[],
  onStack: boolean[],
  comp: number[],
  v: number,
  id: number,
): void {
  let w: number
  do {
    w = stack.pop() as number
    onStack[w] = false
    comp[w] = id
  } while (w !== v)
}

// Iterative Tarjan: returns the component index per node index.
function scc(n: number, adj: number[][]): { comp: number[]; count: number } {
  const index = new Array<number>(n).fill(-1)
  const low = new Array<number>(n).fill(0)
  const onStack = new Array<boolean>(n).fill(false)
  const comp = new Array<number>(n).fill(-1)
  const stack: number[] = []
  let counter = 0
  let count = 0
  for (let s = 0; s < n; s++) {
    if (index[s] !== -1) continue
    const work: Array<[number, number]> = [[s, 0]]
    index[s] = low[s] = counter++
    stack.push(s)
    onStack[s] = true
    while (work.length > 0) {
      const frame = work[work.length - 1]
      const v = frame[0]
      if (frame[1] < adj[v].length) {
        const w = adj[v][frame[1]++]
        if (index[w] === -1) {
          index[w] = low[w] = counter++
          stack.push(w)
          onStack[w] = true
          work.push([w, 0])
        } else if (onStack[w]) {
          low[v] = Math.min(low[v], index[w])
        }
        continue
      }
      work.pop()
      if (work.length > 0) {
        const p = work[work.length - 1][0]
        low[p] = Math.min(low[p], low[v])
      }
      if (low[v] === index[v]) popComponent(stack, onStack, comp, v, count++)
    }
  }
  return { comp, count }
}

// The kind of blockade: blocked_issue is its label or an open blocker (blocked_by holds open
// blockers only), blocked_external its label. On needs_action only the label counts, like
// issueState: an open blocker alone is no blockade there.
export function blockKinds(
  labels: string[],
  openBlockers: number,
  state?: IssueStateName,
): { blockedIssue: boolean; blockedExternal: boolean } {
  return {
    blockedIssue: labels.includes('blocked_issue') || (state !== 'needs_action' && openBlockers > 0),
    blockedExternal: labels.includes('blocked_external'),
  }
}

// An external placeholder node; issueNode overrides the fields of an issue in view.
function blankNode(key: NodeKey, repo: string, number: number): GNode {
  return {
    key,
    repo,
    number,
    title: '',
    url: '',
    milestone: null,
    label_names: [],
    external: true,
    active: false,
    controller: false,
    runner: null,
    state: 'ready',
    blocked: false,
    blockedIssue: false,
    blockedExternal: false,
    wait: 'none',
    waits: null,
    dated: false,
    waitForm: null,
    uphill: false,
    depth: 0,
    waiting: 0,
    weight: 0,
    factor: 0,
    prioWeight: 0,
    cycle: false,
    component: 0,
  }
}

// Who works on the issue: a live run or Controller status is the controller, In progress a person.
function runnerOf(run: Run | undefined, issue: Issue, controller: boolean): GNode['runner'] {
  if (run !== undefined || controller) return 'controller'
  if (issue.status === 'In progress') return 'interactive'
  return null
}

// The node of one issue in view, its phase fields (depth, waiting, ...) still blank.
function issueNode(repo: Repo, issue: Issue, runs: Run[], waiting: Set<number>): GNode {
  const run = liveRun(runs, repo.slug, issue.number)
  const { state, blocked, controller } = issueState(issue, runs, repo.slug, waiting, issue.open_pr)
  // `active` = the issue is being worked on, whatever its final status (needs_action and
  // needs_session can hold for an issue with a live run).
  const active = run !== undefined || issue.status === 'In progress'
  const key = keyOf(repo.slug, issue.number)
  return {
    ...blankNode(key, repo.slug, issue.number),
    title: issue.title,
    url: issue.url,
    milestone: issue.milestone ?? null,
    label_names: issue.label_names ?? [],
    external: false,
    active,
    controller,
    runner: runnerOf(run, issue, controller),
    state,
    blocked,
    ...blockKinds(issue.labels ?? [], issue.blocked_by?.length ?? 0, state),
    uphill: active && isUphill(run),
    factor: issue.factor,
    prioWeight: issue.prio_weight,
  }
}

// One node per issue in view, in repo and issue order.
function makeNodes(repos: Repo[], runs: Run[], waiting: Waiting[]): Map<NodeKey, GNode> {
  const nodes = new Map<NodeKey, GNode>()
  for (const repo of repos) {
    const waits = new Set(waiting.filter((w) => w.repo === repo.slug).map((w) => w.issue))
    for (const issue of repo.issues ?? []) {
      const node = issueNode(repo, issue, runs, waits)
      nodes.set(node.key, node)
    }
  }
  return nodes
}

// The blocker edges; a blocker outside the view gets a blank node appended to `nodes`.
function linkEdges(repos: Repo[], nodes: Map<NodeKey, GNode>): Graph['edges'] {
  const edges: Graph['edges'] = []
  for (const repo of repos) {
    for (const issue of repo.issues ?? []) {
      const to = keyOf(repo.slug, issue.number)
      for (const b of issue.blocked_by ?? []) {
        const from = keyOf(b.repo, b.issue)
        if (!nodes.has(from)) nodes.set(from, blankNode(from, b.repo, b.issue))
        edges.push({ from, to })
      }
    }
  }
  return edges
}

// Condensed DAG: the distinct edges between components, with the in-degree per component.
function condense(
  n: number,
  adj: number[][],
  comp: number[],
  count: number,
): { cadj: Array<Set<number>>; indeg: number[] } {
  const cadj: Array<Set<number>> = Array.from({ length: count }, () => new Set<number>())
  const indeg = new Array<number>(count).fill(0)
  for (let v = 0; v < n; v++) {
    for (const w of adj[v]) {
      if (comp[v] !== comp[w] && !cadj[comp[v]].has(comp[w])) {
        cadj[comp[v]].add(comp[w])
        indeg[comp[w]]++
      }
    }
  }
  return { cadj, indeg }
}

// Longest path depth per component (Kahn); consumes `indeg` and returns the topological order.
function computeDepth(
  count: number,
  cadj: Array<Set<number>>,
  indeg: number[],
): { depth: number[]; queue: number[] } {
  const depth = new Array<number>(count).fill(0)
  const queue: number[] = []
  indeg.forEach((d, c) => d === 0 && queue.push(c))
  for (let h = 0; h < queue.length; h++) {
    const c = queue[h]
    for (const d of cadj[c]) {
      depth[d] = Math.max(depth[d], depth[c] + 1)
      if (--indeg[d] === 0) queue.push(d)
    }
  }
  return { depth, queue }
}

// Waiting: distinct nodes in downstream components, own component excluded.
// O(C*(C+E)), computed once per fetch.
function computeWaiting(count: number, cadj: Array<Set<number>>, members: number[][]): number[] {
  const waiting = new Array<number>(count).fill(0)
  for (let c = 0; c < count; c++) {
    const seen = new Set<number>([c])
    const todo = [...cadj[c]]
    let total = 0
    while (todo.length > 0) {
      const d = todo.pop() as number
      if (seen.has(d)) continue
      seen.add(d)
      total += members[d].length
      todo.push(...cadj[d])
    }
    waiting[c] = total
  }
  return waiting
}

// Weight: longest distance per downstream component over the condensed DAG, relaxed in
// topological order (`queue`); weight = sum of members * 2^(dist-1). O(C*(C+E)), once per fetch.
function computeWeight(
  count: number,
  cadj: Array<Set<number>>,
  members: number[][],
  queue: number[],
): number[] {
  const weight = new Array<number>(count).fill(0)
  const dist = new Array<number>(count)
  for (let c = 0; c < count; c++) {
    dist.fill(0)
    let total = 0
    for (const u of queue) {
      if (u !== c && dist[u] === 0) continue
      for (const d of cadj[u]) dist[d] = Math.max(dist[d], dist[u] + 1)
    }
    for (let d = 0; d < count; d++) {
      if (d !== c && dist[d] > 0) total += members[d].length * 2 ** (dist[d] - 1)
    }
    weight[c] = total
  }
  return weight
}

// What a node waits on: a date (blocked_external with a wait marker, whatever else it carries),
// nothing, a blocker (lowest open number), blocked_external alone, or a blocked_issue label without
// a relation.
function waitOf(
  node: GNode,
  edges: Graph['edges'],
  nodes: Map<NodeKey, GNode>,
  labels: string[],
  marker: Wait | undefined,
): Pick<GNode, 'wait' | 'waits' | 'dated' | 'waitForm'> {
  const form = waitFormOf(marker)
  if (form !== null && marker) {
    return { wait: 'dated', waits: `${WAIT_FORM_TEXT[form]} ${marker.date}`, dated: true, waitForm: form }
  }
  const none = { dated: false, waitForm: null }
  if (!node.blocked) return { wait: 'none', waits: null, ...none }
  const blockers = edges.filter((e) => e.to === node.key).map((e) => nodes.get(e.from) as GNode)
  if (blockers.length > 0) return { wait: 'issue', waits: `waits on ${Math.min(...blockers.map((b) => b.number))}`, ...none }
  if (labels.includes('blocked_external') && !labels.includes('blocked_issue')) return { wait: 'external', waits: 'waits on external', ...none }
  return { wait: 'issue', waits: 'waits on issue', ...none }
}

export function buildGraph(repos: Repo[], runs: Run[], parked: Waiting[] = []): Graph {
  const nodes = makeNodes(repos, runs, parked)
  const edges = linkEdges(repos, nodes)

  const keys = [...nodes.keys()]
  const idx = new Map(keys.map((k, i) => [k, i]))
  const n = keys.length
  const adj: number[][] = keys.map(() => [])
  for (const e of edges) (adj[idx.get(e.from) as number]).push(idx.get(e.to) as number)

  const { comp, count } = scc(n, adj)
  const size = new Array<number>(count).fill(0)
  comp.forEach((c) => size[c]++)
  const selfLoop = new Set<number>()
  for (const e of edges) if (e.from === e.to) selfLoop.add(comp[idx.get(e.from) as number])

  const { cadj, indeg } = condense(n, adj, comp, count)
  const { depth, queue } = computeDepth(count, cadj, indeg)

  const members: number[][] = Array.from({ length: count }, () => [])
  comp.forEach((c, v) => members[c].push(v))
  const waiting = computeWaiting(count, cadj, members)
  const weight = computeWeight(count, cadj, members, queue)

  const labels = new Map<NodeKey, string[]>(
    repos.flatMap((r) => (r.issues ?? []).map((i) => [keyOf(r.slug, i.number), i.labels ?? []] as const)),
  )
  const markers = new Map<NodeKey, Wait>(
    repos.flatMap((r) => (r.issues ?? []).filter((i) => i.wait).map((i) => [keyOf(r.slug, i.number), i.wait as Wait] as const)),
  )
  keys.forEach((k, i) => {
    const node = nodes.get(k) as GNode
    Object.assign(node, waitOf(node, edges, nodes, labels.get(k) ?? [], markers.get(k)))
    const c = comp[i]
    node.component = c
    node.depth = depth[c]
    node.waiting = waiting[c]
    node.weight = weight[c]
    node.cycle = size[c] > 1 || selfLoop.has(c)
  })
  return { nodes, edges }
}

// Every issue that cannot move: it carries blocked_external, or it waits (directly or through a
// chain, following edges from blocker to blocked) on such an issue. The ordinary blocker of a stuck
// issue is not stuck. Breadth-first with a visited set, so a cycle ends.
export function stuckKeys(repos: Repo[], graph: Graph): Set<NodeKey> {
  const out = new Map<NodeKey, NodeKey[]>()
  for (const e of graph.edges) {
    const l = out.get(e.from)
    if (l) l.push(e.to)
    else out.set(e.from, [e.to])
  }
  const stuck = new Set<NodeKey>(
    repos.flatMap((r) =>
      (r.issues ?? []).filter((i) => i.labels?.includes('blocked_external')).map((i) => keyOf(r.slug, i.number)),
    ),
  )
  const queue = [...stuck]
  for (let i = 0; i < queue.length; i++) {
    for (const to of out.get(queue[i]) ?? []) {
      if (stuck.has(to)) continue
      stuck.add(to)
      queue.push(to)
    }
  }
  return stuck
}

// What the Dependencies tab shows of the selected repos, in two lists: stuck (the issue carries
// blocked_external or waits on one that is stuck, see stuckKeys) and ready (the rest in view). In
// view = not an external grey card, repo selected, and its milestone key in milestoneFilter (null or
// absent = all; a closed milestone counts as backlog, like statusBoard). The stuck set is computed
// on the whole graph, so a stuck issue stays stuck when its blocker falls outside the filter.
export function depsSplit(
  repos: Repo[],
  graph: Graph,
  selected: ReadonlySet<string>,
  milestoneFilter: ReadonlySet<string> | null = null,
): { ready: GNode[]; stuck: GNode[] } {
  const stuck = stuckKeys(repos, graph)
  const inView = [...graph.nodes.values()].filter((n) => {
    if (n.external || !selected.has(n.repo)) return false
    if (milestoneFilter == null) return true
    const key =
      n.milestone && isOpenMilestone(n.milestone) ? milestoneKey(n.repo, n.milestone.number) : MILESTONE_FILTER_BACKLOG
    return milestoneFilter.has(key)
  })
  return { ready: inView.filter((n) => !stuck.has(n.key)), stuck: inView.filter((n) => stuck.has(n.key)) }
}

export function isShaping(description: string, issueCount: number): boolean {
  if (issueCount === 0) return true
  return description.split(/\r?\n/).some((l) => l.trim().toLowerCase() === 'status: shaping')
}

export interface Block {
  nr: number
  repo: string
  title: string
  url: string
  state: IssueStateName
  blocked: boolean
  blockedIssue: boolean
  blockedExternal: boolean
  controller: boolean
  waits: string | null
  dated: boolean
  // What the search box matches on.
  doc: SearchDoc
}

const isOpenState = (state: IssueStateName): boolean => state !== 'done'

const GROUP_ORDER: IssueStateName[] = ['done', 'needs_action', 'active', 'ready', 'needs_session']

export interface MilestoneRow {
  blocks: Block[]
  repo: string
  number: number
  title: string
  url: string
  done: number
  open: number
  total: number
  percent: number
  shaping: boolean
  empty: boolean
  outside: GNode[]
  rank: number | null
}

const byRepoNumber = (a: GNode, b: GNode) =>
  (a.repo < b.repo ? -1 : a.repo > b.repo ? 1 : 0) || a.number - b.number

type RepoMilestone = NonNullable<Repo['milestones']>[number]

// Map each node to the nodes that block it (edge target -> edge sources).
function incomingByNode(graph: Graph): Map<NodeKey, NodeKey[]> {
  const incoming = new Map<NodeKey, NodeKey[]>()
  for (const e of graph.edges) {
    const l = incoming.get(e.to) ?? []
    l.push(e.from)
    incoming.set(e.to, l)
  }
  return incoming
}

// Transitive blockers of the milestone's own nodes that are not part of the milestone, sorted.
function outsideBlockers(
  own: GNode[],
  incoming: Map<NodeKey, NodeKey[]>,
  graph: Graph,
): GNode[] {
  const ownKeys = new Set(own.map((n) => n.key))
  const seen = new Set<NodeKey>()
  const todo = own.map((n) => n.key)
  while (todo.length > 0) {
    const k = todo.pop() as NodeKey
    for (const f of incoming.get(k) ?? []) {
      if (seen.has(f)) continue
      seen.add(f)
      todo.push(f)
    }
  }
  return [...seen]
    .filter((k) => !ownKeys.has(k))
    .map((k) => graph.nodes.get(k) as GNode)
    .sort(byRepoNumber)
}

// Own nodes ordered by depth, then by the first node of their component, then by repo and number.
function orderOwnNodes(own: GNode[]): GNode[] {
  const compMin = new Map<number, GNode>()
  for (const n of own) {
    const cur = compMin.get(n.component)
    if (!cur || byRepoNumber(n, cur) < 0) compMin.set(n.component, n)
  }
  return [...own].sort(
    (a, b) =>
      a.depth - b.depth ||
      byRepoNumber(compMin.get(a.component) as GNode, compMin.get(b.component) as GNode) ||
      byRepoNumber(a, b),
  )
}

export const docOfNode = (n: GNode): SearchDoc => ({
  repo: n.repo,
  number: n.number,
  title: n.title,
  milestone: n.milestone?.title ?? null,
  labels: n.label_names,
})

// Exported for the tests.
export const toBlock = (n: GNode): Block => ({
  nr: n.number,
  repo: n.repo,
  title: n.title,
  url: n.url,
  state: n.state,
  blocked: n.blocked,
  blockedIssue: n.blockedIssue,
  blockedExternal: n.blockedExternal,
  controller: n.controller,
  waits: n.waits,
  dated: n.dated,
  doc: docOfNode(n),
})

// The search document of a closed issue: found on number, title and milestone, not on labels.
// Exported: the one rule, also for the closed cards of the Status board.
export function docOfClosed(
  c: { number: number; title: string },
  milestone: string | null,
  repoSlug: string,
): SearchDoc {
  return { repo: repoSlug, number: c.number, title: c.title, milestone, labels: [] }
}

// Blocks of the closed issues of a milestone, by number. Exported for the tests.
export function doneBlocksOf(m: RepoMilestone, repoSlug: string): Block[] {
  return [...(m.closed ?? [])]
    .sort((a, b) => a.number - b.number)
    .map((c) => ({
      nr: c.number,
      repo: repoSlug,
      title: c.title,
      url: c.url,
      state: 'done',
      blocked: false,
      blockedIssue: false,
      blockedExternal: false,
      controller: false,
      waits: null,
      dated: false,
      doc: docOfClosed(c, m.title, repoSlug),
    }))
}

// One state group of the work blocks; in 'ready' the ones without a blockade sign go first.
function groupBlocks(workBlocks: Block[], g: IssueStateName): Block[] {
  const group = workBlocks.filter((b) => b.state === g)
  return g === 'ready'
    ? [...group.filter((b) => !b.blocked), ...group.filter((b) => b.blocked)]
    : group
}

// The open work of a bar: grouped by GROUP_ORDER, within a group in the order of orderOwnNodes.
function openBlocks(own: GNode[]): Block[] {
  const blocks = orderOwnNodes(own).map(toBlock)
  return GROUP_ORDER.filter(isOpenState).flatMap((g) => groupBlocks(blocks, g))
}

// Done blocks first, then the open work.
// Outside blockers have their own column (row.outside); blocks holds the milestone's own.
function milestoneBlocks(m: RepoMilestone, repoSlug: string, own: GNode[]): Block[] {
  return [...doneBlocksOf(m, repoSlug), ...openBlocks(own)]
}

function milestoneRow(
  repo: Repo,
  m: RepoMilestone,
  graph: Graph,
  incoming: Map<NodeKey, NodeKey[]>,
): MilestoneRow {
  const own = [...graph.nodes.values()].filter(
    (n) => !n.external && n.repo === repo.slug && n.milestone?.number === m.number,
  )
  const open = own.length
  const empty = open === 0 && m.done === 0
  return {
    blocks: milestoneBlocks(m, repo.slug, own),
    repo: repo.slug,
    number: m.number,
    title: m.title,
    url: m.url,
    done: m.done,
    open,
    total: m.done + open,
    percent: empty ? 0 : m.done / (m.done + open),
    shaping: isShaping(m.description, m.done + open),
    empty,
    outside: outsideBlockers(own, incoming, graph),
    rank: parseRank(m.description),
  }
}

export function milestoneRows(repos: Repo[], graph: Graph): MilestoneRow[] {
  const incoming = incomingByNode(graph)
  const rows: MilestoneRow[] = []
  for (const repo of repos) {
    for (const m of repo.milestones ?? []) {
      rows.push(milestoneRow(repo, m, graph, incoming))
    }
  }
  return rows
}

// Place of each ranked row within its repo: by rank, ties by input (computed) order.
function placesByRow(rows: MilestoneRow[]): Map<MilestoneRow, number> {
  const byRepo = new Map<string, MilestoneRow[]>()
  for (const r of rows) {
    if (r.rank === null) continue
    const l = byRepo.get(r.repo) ?? []
    l.push(r)
    byRepo.set(r.repo, l)
  }
  const places = new Map<MilestoneRow, number>()
  for (const l of byRepo.values()) {
    // Array.prototype.sort is stable, so equal ranks keep the input order.
    ;[...l].sort((a, b) => (a.rank as number) - (b.rank as number)).forEach((r, i) => places.set(r, i + 1))
  }
  return places
}

// Priority order of rows that are already in computed order: place 1 of every repo, then place 2,
// and so on; within a place the computed order; unranked rows below in computed order.
export function priorityOrder(rows: MilestoneRow[]): MilestoneRow[] {
  const places = placesByRow(rows)
  const index = new Map(rows.map((r, i) => [r, i]))
  const key = (r: MilestoneRow) => places.get(r) ?? Number.POSITIVE_INFINITY
  return [...rows].sort((a, b) => {
    const ka = key(a)
    const kb = key(b)
    if (ka !== kb) return ka < kb ? -1 : 1
    return (index.get(a) as number) - (index.get(b) as number)
  })
}

// 1-based place of a milestone among the ranked milestones of its repo, or null when unranked.
export function placeInRepo(rows: MilestoneRow[], repo: string, number: number): number | null {
  const row = rows.find((r) => r.repo === repo && r.number === number)
  return row === undefined ? null : (placesByRow(rows).get(row) ?? null)
}

// Group 0: shaped; 1: not shaped, with finished issues; 2: not shaped, nothing finished but issues;
// 3: not shaped and empty. "Not shaped" is `row.shaping`, the same rule as the shaping border.
function milestoneGroup(r: MilestoneRow): number {
  if (!r.shaping) return 0
  if (r.done > 0) return 1
  return r.total > 0 ? 2 : 3
}

export function sortMilestoneRows(rows: MilestoneRow[]): MilestoneRow[] {
  return [...rows].sort((a, b) => {
    const ga = milestoneGroup(a)
    const gb = milestoneGroup(b)
    let within = 0
    if (ga === gb) {
      if (ga === 0) within = b.percent - a.percent || a.open - b.open
      else if (ga === 1) within = b.done - a.done
      else if (ga === 2) within = b.total - a.total
    }
    return (
      ga - gb ||
      within ||
      (a.repo < b.repo ? -1 : a.repo > b.repo ? 1 : 0) ||
      a.number - b.number
    )
  })
}

// The one rule for "this milestone is still running"; a closed one counts as backlog.
export function isOpenMilestone(ref: MilestoneRef | null): boolean {
  return ref !== null && ref.state.toLowerCase() === 'open'
}

export type BlockOrder = 'state' | 'number'

// The blocks of a row in the chosen order. They come in the state order; by number the finished
// ones stay in front, so a bar still reads as progress.
export function inBlockOrder<T extends Block>(blocks: T[], order: BlockOrder): T[] {
  if (order === 'state') return blocks
  return [...blocks].sort((a, b) => Number(isOpenState(a.state)) - Number(isOpenState(b.state)) || (a.repo < b.repo ? -1 : a.repo > b.repo ? 1 : 0) || a.nr - b.nr)
}

export interface BacklogBlock extends Block {
  // Title of the closed milestone the issue is still in; null when it has none.
  closedMilestone: string | null
}

// The blocks of the Backlog row: the open issues without an open milestone, in the order of the
// open work of a milestone bar.
export function backlogBlocks(
  graph: Graph,
  selected: ReadonlySet<string>,
  q: SearchQuery = { kind: 'none' },
): BacklogBlock[] {
  const own = [...graph.nodes.values()].filter(
    (n) => !n.external && selected.has(n.repo) && !isOpenMilestone(n.milestone),
  )
  return openBlocks(own)
    .filter((b) => matchesSearch(q, b.doc))
    .map((b) => ({
      ...b,
      closedMilestone: graph.nodes.get(keyOf(b.repo, b.nr))?.milestone?.title ?? null,
    }))
}

export interface StatusCard {
  key: NodeKey
  repo: string
  number: number
  title: string
  url: string
  // Only set for an open milestone; otherwise null (backlog).
  milestone: MilestoneRef | null
  runner: 'controller' | 'interactive' | null
  state: IssueStateName
  blocked: boolean
  blockedIssue: boolean
  blockedExternal: boolean
  // The issue lies with the controller (GNode.controller).
  controller: boolean
  // What the blockade waits on: `waits on 375` (lowest open blocker, no #), `waits on external`, or
  // `waits on issue` for a blocked_issue label without a blocked_by relation (GitLab Free). Null
  // without a blockade.
  waits: string | null
  // The kind of that wait, for the sort and the Waits filter of the board.
  wait: WaitKind
  dated: boolean
  // The form of the wait marker of a dated blockade; null without one.
  waitForm: WaitForm | null
}

// What a card waits on: nothing, another issue (a blocker or blocked_issue), a third party
// (blocked_external without a marker), or a date (blocked_external with a marker, whatever else
// blocks it). The order is the sort order inside a column.
export type WaitKind = 'none' | 'issue' | 'external' | 'dated'
export const WAIT_ORDER: readonly WaitKind[] = ['none', 'issue', 'external', 'dated']

// The forms of a wait marker and the words a card puts before its date.
export type WaitForm = 'until' | 'check_on'
const WAIT_FORM_TEXT: Record<WaitForm, string> = { until: 'waits until', check_on: 'check on' }

// The form of a wait as the API sends it, narrowed; null without a wait or for an unknown form.
function waitFormOf(wait: Wait | null | undefined): WaitForm | null {
  if (!wait || !Object.hasOwn(WAIT_FORM_TEXT, wait.form)) return null
  return wait.form as WaitForm
}

export interface StatusColumn {
  state: IssueStateName
  cards: StatusCard[]
}

export const MILESTONE_FILTER_BACKLOG = 'backlog'
export const milestoneKey = (repo: string, number: number): string => `${repo}#m${number}`

// The columns of the status board and the states of the legend. Blocked is no column: it is the
// blockade sign on the card.
export const STATUS_ORDER: IssueStateName[] = ['needs_session', 'ready', 'active', 'needs_action', 'done']

// The tier of a card inside its column, sorted after the wait and before the weight: in active the
// controller's own work sinks, and in needs action an open question comes first and a needs_action
// label alone last; the other columns have no tier.
function statusTier(card: StatusCard, issue: Issue | undefined): number {
  switch (card.state) {
    case 'active':
      return card.runner === 'controller' ? 1 : 0
    case 'needs_action':
      return issue?.open_question ? 0 : 1
    default:
      return 0
  }
}

// The cards of the closed issues of a milestone that match the search.
function closedCards(repoSlug: string, m: RepoMilestone, q: SearchQuery): StatusCard[] {
  return (m.closed ?? [])
    .filter((c) => matchesSearch(q, docOfClosed(c, m.title, repoSlug)))
    .map((c) => ({
      key: keyOf(repoSlug, c.number),
      repo: repoSlug,
      number: c.number,
      title: c.title,
      url: c.url,
      // The API lists only open milestones, hence state 'open'.
      milestone: { number: m.number, title: m.title, state: 'open', url: m.url },
      runner: null,
      state: 'done',
      wait: 'none',
      waits: null,
      dated: false,
      waitForm: null,
      blocked: false,
      blockedIssue: false,
      blockedExternal: false,
      controller: false,
    }))
}

// Stable partition: the cards that are a number hit first, the rest keeps its order.
function numberHitsFirst(cards: StatusCard[], q: SearchQuery): StatusCard[] {
  if (!hasQuery(q)) return cards
  const hit = (c: StatusCard) =>
    isNumberHit(q, docOfClosed(c, null, c.repo))
  return [...cards.filter(hit), ...cards.filter((c) => !hit(c))]
}

// filter: null = everything on; otherwise keys of milestoneKey() and MILESTONE_FILTER_BACKLOG.
// waits: null = every kind on; otherwise the kinds of WaitKind to show (a done card waits on none).
export function statusBoard(
  repos: Repo[],
  graph: Graph,
  filter: ReadonlySet<string> | null,
  waits: ReadonlySet<WaitKind> | null = null,
  q: SearchQuery = { kind: 'none' },
): { columns: StatusColumn[]; open: number } {
  const slugs = new Set(repos.map((r) => r.slug))
  const weight = new Map<NodeKey, number>()
  const columns = new Map<IssueStateName, StatusCard[]>(STATUS_ORDER.map((s) => [s, []]))
  const keep = (key: string) => filter === null || filter.has(key)
  const keepWait = (kind: WaitKind) => waits === null || waits.has(kind)
  const issues = new Map<NodeKey, Issue>(
    repos.flatMap((r) => (r.issues ?? []).map((i) => [keyOf(r.slug, i.number), i] as const)),
  )

  for (const node of graph.nodes.values()) {
    if (node.external || !slugs.has(node.repo) || !isOpenState(node.state)) continue
    const ms = isOpenMilestone(node.milestone) ? node.milestone : null
    if (!keep(ms ? milestoneKey(node.repo, ms.number) : MILESTONE_FILTER_BACKLOG)) continue
    if (!keepWait(node.wait)) continue
    if (!matchesSearch(q, docOfNode(node))) continue
    weight.set(node.key, node.prioWeight)
    columns.get(node.state)?.push({
      key: node.key,
      repo: node.repo,
      number: node.number,
      title: node.title,
      url: node.url,
      milestone: ms,
      runner: node.runner,
      state: node.state,
      blocked: node.blocked,
      blockedIssue: node.blockedIssue,
      blockedExternal: node.blockedExternal,
      controller: node.controller,
      wait: node.wait,
      waits: node.waits,
      dated: node.dated,
      waitForm: node.waitForm,
    })
  }

  const done = columns.get('done') as StatusCard[]
  for (const repo of repos) {
    for (const m of repo.milestones ?? []) {
      if (!keep(milestoneKey(repo.slug, m.number)) || !keepWait('none')) continue
      done.push(...closedCards(repo.slug, m, q))
    }
  }

  let open = 0
  const out: StatusColumn[] = STATUS_ORDER.map((state) => {
    const cards = columns.get(state) as StatusCard[]
    if (state === 'done') cards.sort((a, b) => b.number - a.number)
    else {
      const tier = new Map(cards.map((c) => [c.key, statusTier(c, issues.get(c.key))]))
      cards.sort(
        (a, b) =>
          WAIT_ORDER.indexOf(a.wait) - WAIT_ORDER.indexOf(b.wait) ||
          (tier.get(a.key) ?? 0) - (tier.get(b.key) ?? 0) ||
          (weight.get(b.key) ?? 0) - (weight.get(a.key) ?? 0) ||
          a.number - b.number,
      )
      open += cards.length
    }
    return { state, cards: numberHitsFirst(cards, q) }
  })
  return { columns: out, open }
}

export type SearchView = 'deps' | 'milestones' | 'status'

// found of total over the docs a view shows; no term finds all. `view` only names the caller: the
// caller picks the docs, and the counting rule per view is its own. Status: the docs of the open
// cards only. Milestones: every block in view, open and closed, plus the Backlog. Deps: ready and
// stuck.
export function searchTotals(
  _view: SearchView,
  docs: SearchDoc[],
  q: SearchQuery,
): { found: number; total: number } {
  return { found: docs.filter((d) => matchesSearch(q, d)).length, total: docs.length }
}

// True when some item in view matches; the condition of the empty state. The caller picks the docs,
// for every view open and closed ones (on Status too, unlike searchTotals). Without a term
// everything matches, so the empty state never shows.
export function hasVisibleMatch(_view: SearchView, docs: SearchDoc[], q: SearchQuery): boolean {
  return !hasQuery(q) || docs.some((d) => matchesSearch(q, d))
}
