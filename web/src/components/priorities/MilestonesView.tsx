import { blockTitle } from '@/lib/priorities/blockTitle'
import { ChevronDown, ChevronRight, ChevronUp } from 'lucide-react'
import { EmptyState } from '@/components/EmptyState'
import { issueHref } from '@/lib/issueHref'
import { MilestoneTitle } from './MilestoneTitle'
import { useLayoutEffect, useRef, useState, type CSSProperties, type JSX } from 'react'
import {
  backlogBlocks,
  docOfNode,
  inBlockOrder,
  milestoneRows,
  placeInRepo,
  priorityOrder,
  sortMilestoneRows,
  type BacklogBlock,
  type Block as BlockData,
  type BlockOrder,
  type GNode,
  type MilestoneRow,
} from '@/lib/priorities/derive'
import { canMove } from '@/lib/priorities/moves'
import { NO_MILESTONE_COLOR } from '@/lib/priorities/palette'
import { matchesHighlight, showsSign, type Highlight } from '@/lib/priorities/highlight'
import { minLabelWidth } from '@/lib/priorities/labelWidth'
import { NO_QUERY, type SearchQuery } from '@/lib/searchMatch'
import { cn } from '@/lib/utils'
import { Block } from './Block'
import { BacklogSuggestions } from './BacklogSuggestions'
import { DIMMED_CLASS } from './dimmed'
import type { ViewProps } from './types'

// A block shows its number only from minLabelWidth of its row on; below it the hover title stays.
const BAR_GAP = 2
// Narrowest a done block gets when the open blocks claim minLabelWidth (the `min-w-[3px]` below).
const MIN_DONE_WIDTH = 3

// Which blocks of the bar carry their number: all, when every block gets its width; else only
// the open ones, at their width each with the done blocks narrower; else none.
// No number on any block: the shared last step of BarLabels and WidthMode.
const NONE = 'none'
type BarLabels = 'all' | 'open' | typeof NONE

// How wide a block claims to be: wide gives a blocked block room for its sign, current gives every
// block the width of its number, none shows no numbers.
type WidthMode = 'wide' | 'current' | typeof NONE
const WITH_NUMBERS: readonly WidthMode[] = ['wide', 'current']

type Blockade = Pick<BlockData, 'state' | 'blockedIssue' | 'blockedExternal' | 'dated'>

// Blocked for the width: the block draws a sign. A needs action issue never does (showsSign).
function isBlocked(b: Blockade): boolean {
  const sign = showsSign(b)
  return sign.left || sign.right
}

// The width one block of a row claims in a mode; 0 in mode none.
function blockWidth(b: Blockade, own: { nr: number }[], mode: WidthMode): number {
  if (mode === NONE) return 0
  return minLabelWidth(own, mode === 'wide' && isBlocked(b))
}

const sumWidth = (blocks: BlockData[], widthOf: (b: BlockData) => number): number =>
  blocks.reduce((sum, b) => sum + widthOf(b), 0)

function barLabels(barWidth: number, blocks: BlockData[], open: BlockData[], widthOf: (b: BlockData) => number): BarLabels {
  if (blocks.length === 0) return NONE
  const room = barWidth - BAR_GAP * (blocks.length - 1)
  if (sumWidth(blocks, widthOf) <= room) return 'all'
  const done = (blocks.length - open.length) * MIN_DONE_WIDTH
  if (open.length > 0 && room - sumWidth(open, widthOf) >= done) return 'open'
  return NONE
}

// The bar first tries the wider blocked blocks, then the width of now, and else shows no numbers.
function barLayout(barWidth: number, own: BlockData[], open: BlockData[]): { mode: WidthMode; labels: BarLabels } {
  for (const mode of WITH_NUMBERS) {
    const labels = barLabels(barWidth, own, open, (b) => blockWidth(b, own, mode))
    if (labels !== NONE) return { mode, labels }
  }
  return { mode: NONE, labels: NONE }
}

// The width an open block of the bar gets: a fixed width when only the open blocks carry their
// number, else a minimum next to flex-1, so a roomy bar stays filled. A done block stays flex.
function barBlockStyle(b: BlockData, labels: BarLabels, width: number): CSSProperties | undefined {
  if (!isOpen(b) || labels === NONE) return undefined
  return labels === 'open' ? { width } : { minWidth: width }
}

// One width for every outside-blocker column, so all bars start at the same x. The column holds at
// most MAX_OUTSIDE blocks; the rest collapse into one "+N" block.
const OUTSIDE_COL = 'shrink-0 flex justify-end items-center gap-0.5'
const MAX_OUTSIDE = 3
// An outside block has `px-0.5` and a 1.5 px border on each side round its number.
const OUTSIDE_FRAME = 4 + 3
const OUTSIDE_GAP = 2

// The outside blockers a row shows as a block of their own; the rest fold into "+N".
const shownOutside = (row: MilestoneRow): GNode[] =>
  row.outside.length > MAX_OUTSIDE ? row.outside.slice(0, MAX_OUTSIDE - 1) : row.outside

// An outside block draws the border of its own milestone, not the controller border; the controller
// mark shows only where that border shows, so its tooltip and highlight leave it out.
const asOutside = (n: GNode): GNode => ({ ...n, controller: false })

const outsideNrs = (nodes: GNode[]) => nodes.map((n) => ({ nr: n.number }))

// Room for MAX_OUTSIDE blocks that each show the longest shown number of the view, with room for
// the sign once a shown outside blocker is blocked.
function outsideColWidth(rows: MilestoneRow[]): number {
  const shown = rows.flatMap(shownOutside)
  const block = minLabelWidth(outsideNrs(shown), shown.some(isBlocked)) + OUTSIDE_FRAME
  return MAX_OUTSIDE * block + (MAX_OUTSIDE - 1) * OUTSIDE_GAP
}

const ROW = 'grid grid-cols-1 items-center gap-4 rounded-lg border p-4 sm:grid-cols-[240px_1fr_110px]'

const colorOf = (colors: Map<string, string>, n: GNode): string =>
  n.milestone ? (colors.get(`${n.repo}#m${n.milestone.number}`) ?? NO_MILESTONE_COLOR) : NO_MILESTONE_COLOR

// Open is every state but done: the blocks that still carry work.
const isOpen = (b: BlockData): boolean => b.state !== 'done'

// The open issues of a row: how many are active and how many are not yet.
function openCounts(blocks: BlockData[]): string {
  const open = blocks.filter(isOpen)
  const active = open.filter((b) => b.state === 'active').length
  return `${active} active · ${open.length - active} not yet`
}

function meta(row: MilestoneRow, own: BlockData[]): string {
  const base = `${row.done} done · ${openCounts(own)}`
  const n = row.outside.length
  return n === 0 ? base : `${base} · ${n} outside blocker${n === 1 ? '' : 's'}`
}

// Up/down state of one row in Priority mode; absent in Computed mode.
interface Moves {
  place: number | null
  up: boolean
  down: boolean
  onMove: (dir: 'up' | 'down') => void
}

const MOVE_BTN =
  'flex size-6 pointer-coarse:size-11 items-center justify-center rounded border border-border text-muted-foreground hover:bg-muted disabled:cursor-not-allowed disabled:opacity-40'

function MoveButtons({ moves, title }: { moves: Moves; title: string }): JSX.Element {
  return (
    <div className="flex shrink-0 flex-col gap-0.5">
      <button
        type="button"
        aria-label={`${title} up`}
        title="Up"
        className={MOVE_BTN}
        disabled={!moves.up}
        onClick={() => moves.onMove('up')}
      >
        <ChevronUp aria-hidden className="size-3.5" />
      </button>
      <button
        type="button"
        aria-label={`${title} down`}
        title="Down"
        className={MOVE_BTN}
        disabled={!moves.down}
        onClick={() => moves.onMove('down')}
      >
        <ChevronDown aria-hidden className="size-3.5" />
      </button>
    </div>
  )
}

function useWidth<T extends HTMLElement>(): [React.RefObject<T | null>, number] {
  const ref = useRef<T>(null)
  const [width, setWidth] = useState(0)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const measure = () => setWidth(el.getBoundingClientRect().width)
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return [ref, width]
}

function Row({
  row,
  colors,
  moves,
  blockOrder,
  highlight,
  search,
  outsideWidth,
}: {
  row: MilestoneRow
  colors: Map<string, string>
  moves?: Moves
  blockOrder: BlockOrder
  highlight?: Highlight | null
  // Dims what the term does not find; every block keeps its place in the bar. Absent = no term.
  search?: SearchQuery
  outsideWidth: number
}): JSX.Element {
  const color = colors.get(`${row.repo}#m${row.number}`) ?? NO_MILESTONE_COLOR
  const [barRef, barWidth] = useWidth<HTMLDivElement>()
  // Outside blockers have their own column (row.outside); the bar holds the milestone's own blocks.
  const own = inBlockOrder(row.blocks, blockOrder)
  const open = own.filter(isOpen)
  const { mode, labels } = barLayout(barWidth, own, open)
  // The bar shows the number of every open issue unless even the open blocks are too narrow;
  // only then does the row name its open issues in a line of its own.
  const todo = labels === NONE ? open : []
  const overflows = row.outside.length > MAX_OUTSIDE
  const outside = shownOutside(row).map(asOutside)
  const outsideNumbers = outsideNrs(outside)
  const collapsed = overflows ? row.outside.slice(MAX_OUTSIDE - 1).map(asOutside) : []
  const q = search ?? NO_QUERY
  const isDimmed = (issue: BlockData) => !matchesHighlight(highlight, issue, { q, doc: issue.doc })
  const isDimmedNode = (n: GNode) => !matchesHighlight(highlight, n, { q, doc: docOfNode(n) })
  // The "+N" block stands for several issues: it stays lit as long as one of them matches.
  const moreDimmed = collapsed.every(isDimmedNode)
  return (
    <div
      data-testid={`ms-${row.repo}#m${row.number}`}
      className={ROW}
    >
      <div className="flex items-start gap-2.5 font-semibold">
        {moves && <MoveButtons moves={moves} title={row.title} />}
        <i
          data-testid="swatch"
          className="mt-0.5 size-3.5 shrink-0 rounded-sm"
          style={{ background: color }}
        />
        <div>
          <MilestoneTitle title={row.title} url={row.url} />
          {moves && moves.place !== null && (
            <>
              <small
                data-testid="place"
                aria-hidden
                title="place in the repo"
                className="ml-1.5 align-super text-2xs font-semibold text-muted-foreground"
              >
                {moves.place}
              </small>
              <span className="sr-only">{`, place ${moves.place}`}</span>
            </>
          )}
          <small className="block text-xs font-normal text-muted-foreground">{meta(row, own)}</small>
        </div>
      </div>
      <div>
        <div className="flex items-center gap-2">
          <div data-testid="outside-col" className={OUTSIDE_COL} style={{ width: outsideWidth }}>
            {outside.map((n) => (
              <Block
                key={n.key}
                testId="outside"
                state={n.state}
                blockedIssue={n.blockedIssue}
                blockedExternal={n.blockedExternal}
                dated={n.dated}
                color={colorOf(colors, n)}
                borderColor={colorOf(colors, n)}
                title={blockTitle(`${n.number} ${n.title}`, n)}
                href={issueHref(n.repo, n.number, n.url)}
                label={n.number}
                dimmed={isDimmedNode(n)}
                className="h-[18px] px-0.5"
                style={{ minWidth: minLabelWidth(outsideNumbers, isBlocked(n)) + OUTSIDE_FRAME }}
              />
            ))}
            {overflows && (
              <span
                data-testid="outside-more"
                data-dimmed={moreDimmed}
                title={collapsed.map((n) => blockTitle(`${n.number} ${n.title}`, n)).join('\n')}
                className={cn(
                  'flex h-[18px] min-w-[26px] items-center justify-center rounded border-2 border-outline px-0.5 text-2xs font-bold text-on-surface-variant',
                  moreDimmed && DIMMED_CLASS,
                )}
              >
                +{collapsed.length}
              </span>
            )}
          </div>
          <div
            ref={barRef}
            data-testid="bar"
            data-shaping={row.shaping ? 'true' : 'false'}
            className={`relative flex h-[18px] min-w-0 flex-1 gap-0.5 ${
              row.shaping ? 'rounded-sm outline-[1.5px] outline-dashed outline-offset-2 outline-outline' : ''
            }`}
          >
            {own.length === 0 ? (
              <span data-testid="no-issues" className="text-xs text-muted-foreground">
                no issues yet
              </span>
            ) : (
              own.map((b) => {
                // Only the open blocks carry their number: each claims its width, the done ones share the rest.
                const fixed = labels === 'open' && isOpen(b)
                const wide = labels === 'all' || fixed
                return (
                  <Block
                    key={`${b.repo}#${b.nr}`}
                    state={b.state}
                    blockedIssue={b.blockedIssue}
                    blockedExternal={b.blockedExternal}
                    dated={b.dated}
                    // The clock fits left of the number only where the blocked block is wider.
                    clock={mode === 'wide'}
                    controller={b.controller}
                    color={color}
                    title={blockTitle(`${b.nr} ${b.title}`, b)}
                    href={issueHref(b.repo, b.nr, b.url)}
                    label={wide ? b.nr : undefined}
                    dimmed={isDimmed(b)}
                    className={`h-full ${fixed ? 'shrink-0' : 'min-w-[3px] flex-1'}`}
                    style={barBlockStyle(b, labels, blockWidth(b, own, mode))}
                  />
                )
              })
            )}
          </div>
        </div>
        {todo.length > 0 && (
          <div data-testid="todo-list" className="mt-2 flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
            to do:
            {todo.map((b) => (
              <b key={`${b.repo}#${b.nr}`} data-dimmed={isDimmed(b)} className={cn('font-semibold', isDimmed(b) && DIMMED_CLASS)}>
                {b.nr}
              </b>
            ))}
          </div>
        )}
      </div>
      <div className="sm:text-right">
        <b className={`text-stat font-bold ${row.shaping ? 'text-muted-foreground' : ''}`}>
          {Math.round(row.percent * 100)}%
        </b>
        <small className="block text-xs text-muted-foreground">
          {row.shaping ? 'provisional' : `${row.open} to do`}
        </small>
      </div>
    </div>
  )
}

// Whether the backlog is unfolded, and the click that changes it; off while a search hit forces it open.
interface Fold {
  open: boolean
  onToggle: () => void
  disabled: boolean
}

function BacklogTitle({ fold }: { fold?: Fold }): JSX.Element {
  if (fold === undefined) return <>Open issues</>
  const Icon = fold.open ? ChevronDown : ChevronRight
  return (
    <button
      type="button"
      aria-expanded={fold.open}
      disabled={fold.disabled}
      className="inline-flex min-h-6 items-center gap-1 rounded hover:underline disabled:cursor-default disabled:no-underline pointer-coarse:min-h-11"
      onClick={fold.onToggle}
    >
      Backlog
      <Icon aria-hidden className="size-3.5" />
    </button>
  )
}

// The open issues without an open milestone. There is no progress to show, so its blocks have one
// width with a number (wider only for a number of five digits or more) and wrap over as many lines as they need. Next to milestones the row
// folds; without any milestone it is all there is, so it has no fold and stays open.
function BacklogRow({
  blocks,
  prefix,
  indent,
  fold,
  highlight,
  outsideWidth,
  judgedRepos,
}: {
  blocks: BacklogBlock[]
  // More than one repo in view: the hover title names the repo.
  prefix: boolean
  // Keeps the swatch in line with the rows that have move buttons.
  indent: boolean
  fold?: Fold
  highlight?: Highlight | null
  // The width of the outside-blocker column of the milestone rows.
  outsideWidth: number
  // The repos in view that have a backlog, in view order: each gets its own panel.
  judgedRepos: string[]
}): JSX.Element {
  const open = fold === undefined || fold.open
  // The fixed width holds four digits; a longer number widens every block to its widest chip. One
  // blocked block gives every block room for the sign: they all stay equally wide.
  const blockStyle = { minWidth: minLabelWidth(blocks, blocks.some(isBlocked)) }
  const titleOf = (b: BacklogBlock) =>
    blockTitle(`${prefix ? `${b.repo} ` : ''}${b.nr} ${b.title}`, b) +
    (b.closedMilestone === null ? '' : ` · ${b.closedMilestone} (closed)`)
  return (
    <div data-testid="backlog" className={ROW}>
      <div className="flex items-start gap-2.5 font-semibold">
        {indent && <span aria-hidden className="w-6 shrink-0 pointer-coarse:w-11" />}
        <i className="mt-0.5 size-3.5 shrink-0 rounded-sm" style={{ background: NO_MILESTONE_COLOR }} />
        <div>
          <BacklogTitle fold={fold} />
          <small className="block text-xs font-normal text-muted-foreground">
            {`no milestone · ${openCounts(blocks)}`}
          </small>
        </div>
      </div>
      {open ? (
        <div className="flex items-start gap-2">
          {/* As wide as the outside-blocker column, so the blocks start where the bars do; on a phone they take the full width. */}
          <div data-testid="backlog-spacer" className="hidden shrink-0 sm:block" style={{ width: outsideWidth }} />
          <div data-testid="backlog-blocks" className="flex min-w-0 flex-1 flex-wrap gap-1">
            {blocks.map((b) => (
              <Block
                key={`${b.repo}#${b.nr}`}
                state={b.state}
                blockedIssue={b.blockedIssue}
                blockedExternal={b.blockedExternal}
                dated={b.dated}
                controller={b.controller}
                color={NO_MILESTONE_COLOR}
                title={titleOf(b)}
                href={issueHref(b.repo, b.nr, b.url)}
                label={b.nr}
                dimmed={!matchesHighlight(highlight, b)}
                className="h-[18px] w-10"
                style={blockStyle}
              />
            ))}
          </div>
        </div>
      ) : (
        <div className="hidden sm:block" />
      )}
      <div className="sm:text-right">
        <b className="text-stat font-bold">{blocks.length}</b>
        <small className="block text-xs text-muted-foreground">to do</small>
      </div>
      {open && <BacklogSuggestions repos={judgedRepos} />}
    </div>
  )
}

// Sets what has no priority, or no milestone, apart from the rows above it.
function Divider({ label }: { label?: string }): JSX.Element {
  if (label === undefined) return <hr className="mt-3 border-border" />
  return <h4 className="mt-3 border-t border-border pt-3 text-compact font-semibold">{label}</h4>
}

// The up/down state of each row in Priority order. The repo filter hides whole repos, so the rows
// of a shown repo are all its milestones.
function rowMoves(
  rows: MilestoneRow[],
  onMove: ViewProps['onMove'],
  pendingRepos: ViewProps['pendingRepos'],
): (row: MilestoneRow) => Moves {
  const byRepo = new Map<string, MilestoneRow[]>()
  for (const r of rows) byRepo.set(r.repo, [...(byRepo.get(r.repo) ?? []), r])
  return (row) => {
    const own = byRepo.get(row.repo) as MilestoneRow[]
    const free = onMove !== undefined && !(pendingRepos?.has(row.repo) ?? false)
    return {
      place: placeInRepo(own, row.repo, row.number),
      up: free && canMove(own, row.number, 'up'),
      down: free && canMove(own, row.number, 'down'),
      onMove: (dir) => onMove?.(row, dir),
    }
  }
}

// The fold of the backlog next to milestones; none without any, then the backlog is all there is.
// A search hit forces it open with the button off; backlogOpen stays as the reader stored it.
function backlogFold(hasMilestones: boolean, open: boolean, forced: boolean, onOpen: ViewProps['onBacklogOpen']): Fold | undefined {
  if (!hasMilestones) return undefined
  return { open: open || forced, onToggle: () => onOpen?.(!open), disabled: forced }
}

export function MilestonesView({
  graph,
  repos,
  selected,
  colors,
  order = 'computed',
  onMove,
  pendingRepos,
  blockOrder = 'state',
  backlogOpen = false,
  onBacklogOpen,
  highlight,
  search,
  forceOpen,
}: ViewProps): JSX.Element {
  const computed = sortMilestoneRows(
    milestoneRows(
      repos.filter((r) => selected.has(r.slug)),
      graph,
    ),
  )
  const priority = order === 'priority'
  const rows = priority ? priorityOrder(computed) : computed
  const movesOf = priority ? rowMoves(rows, onMove, pendingRepos) : () => undefined
  // The backlog keeps only what the term finds; the bars dim instead.
  const backlog = inBlockOrder(backlogBlocks(graph, selected, search), blockOrder)
  // In priority order the rows without a rank go below the ranked ones, with the backlog. As long
  // as no milestone has a rank nothing is set apart: the backlog is simply the last row.
  const ranked = rows.some((r) => r.rank !== null)
  const split = priority && ranked
  const top = split ? rows.filter((r) => r.rank !== null) : rows
  const below = split ? rows.filter((r) => r.rank === null) : []
  const outsideWidth = outsideColWidth(rows)
  const renderRow = (row: MilestoneRow) => (
    <Row
      key={`${row.repo}#m${row.number}`}
      row={row}
      colors={colors}
      moves={movesOf(row)}
      blockOrder={blockOrder}
      highlight={highlight}
      search={search}
      outsideWidth={outsideWidth}
    />
  )
  const hasMilestones = rows.length > 0
  const fold = backlogFold(hasMilestones, backlogOpen, forceOpen?.backlog === true, onBacklogOpen)
  return (
    <div data-testid="view-milestones" className="flex flex-col gap-3">
      {!hasMilestones && backlog.length === 0 && (
        <EmptyState what="No open milestones." next="Create a milestone on the forge and give it issues; it appears here." />
      )}
      {top.map(renderRow)}
      {ranked && below.length + backlog.length > 0 && <Divider label={priority ? 'No priority yet' : undefined} />}
      {below.map(renderRow)}
      {backlog.length > 0 && (
        <BacklogRow blocks={backlog} judgedRepos={repos.map((r) => r.slug).filter((slug) => backlog.some((b) => b.repo === slug))} prefix={selected.size > 1} indent={priority && hasMilestones} fold={fold} highlight={highlight} outsideWidth={outsideWidth} />
      )}
    </div>
  )
}
