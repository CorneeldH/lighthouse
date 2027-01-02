import type { Repo } from '@/api/lighthouse'
import { ListOrdered } from 'lucide-react'
import { type JSX, useEffect, useMemo, useState } from 'react'
import { EmptyState } from '@/components/EmptyState'
import { Panel } from '@/components/Panel'
import { SourceNotices } from '@/components/SourceNotices'
import { useMilestoneRanks, usePriorities } from '@/lib/queries'
import { sourcesSettled } from '@/lib/sourcePoll'
import {
  buildGraph,
  depsSplit,
  MILESTONE_FILTER_BACKLOG,
  milestoneKey,
  milestoneRows,
  priorityOrder,
  sortMilestoneRows,
  statusBoard,
  WAIT_ORDER,
  type MilestoneRow,
  type WaitKind,
} from '@/lib/priorities/derive'
import type { Highlight } from '@/lib/priorities/highlight'
import { planMove } from '@/lib/priorities/moves'
import { assignColors, NO_MILESTONE_COLOR } from '@/lib/priorities/palette'
import { loadPrefs, savePrefs, type ViewId } from '@/lib/priorities/prefs'
import { forgeSearchLinks } from '@/lib/priorities/searchParam'
import { useRepoFilter } from '@/lib/repoFilter'
import { DepsView } from './DepsView'
import { MilestonesView } from './MilestonesView'
import { Toolbar } from './Toolbar'
import { StatusView } from './StatusView'
import { useSearch } from './useSearch'

// What the tab says while none of the selected repos has data to show and one of them still loads,
// refreshes or failed: the views would claim an emptiness that may not hold (UI-16).
const PENDING = { what: 'Nothing yet in the repos read so far.', next: 'A repo that is still loading or failed to refresh is named above.' }

export function PrioritiesTab(): JSX.Element {
  const [prefs, setPrefs] = useState(loadPrefs)
  // The server reads every repo except the hidden ones.
  const { hidden, toggle: toggleRepo, setAll: setAllRepos } = useRepoFilter()
  const { data, error, isPending } = usePriorities(hidden)
  // A passing look, like the lit chain of the graph: it outlives a change of view, not of page.
  const [highlight, setHighlight] = useState<Highlight | null>(null)
  // On window, after every listener on document: an open menu or a lit chain takes Escape first and
  // marks it as handled. Status shows no legend, so Escape there leaves the hidden choice alone.
  useEffect(() => {
    if (prefs.view === 'status') return
    const clear = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !e.defaultPrevented) setHighlight(null)
    }
    window.addEventListener('keydown', clear)
    return () => window.removeEventListener('keydown', clear)
  }, [prefs.view])
  const ranks = useMilestoneRanks()
  // The repos in the answer: the chosen ones that have an overview.
  const repos = useMemo(() => data?.repos ?? [], [data])
  // Every configured repo, from the sources: a repo switched off or without items stays a chip.
  const sources = useMemo(() => data?.sources ?? [], [data])
  const slugs = useMemo(() => sources.map((s) => s.slug), [sources])
  const selected = useMemo(() => new Set(slugs.filter((s) => !hidden.includes(s))), [hidden, slugs])
  // Every open milestone of every repo in the answer plus the backlog key. A stored key of a repo
  // outside the answer is kept, so that repo keeps its choices; one of a milestone that no longer
  // exists is ignored.
  const msKeys = useMemo(
    () => [
      ...repos.flatMap((r) => (r.milestones ?? []).map((m) => milestoneKey(r.slug, m.number))),
      MILESTONE_FILTER_BACKLOG,
    ],
    [repos],
  )
  const milestoneSelected = useMemo(() => {
    return new Set(msKeys.filter((k) => !prefs.hiddenMilestones.includes(k)))
  }, [prefs.hiddenMilestones, msKeys])
  // null = every kind on.
  const waitsSelected = useMemo(() => new Set<WaitKind>(prefs.waits ?? WAIT_ORDER), [prefs.waits])
  const graph = useMemo(() => buildGraph(repos, data?.runs ?? [], data?.waiting ?? []), [repos, data])
  // The search term, in the address (pq), not in the prefs: it outlives a change of view and a reload.
  const search = useSearch(prefs.view, { repos, graph, selected, milestoneFilter: milestoneSelected, waitFilter: waitsSelected })
  const derived = useMemo(() => {
    const inView = repos.filter((r) => selected.has(r.slug))
    const rows = milestoneRows(inView, graph)
    const statusMilestones = inView.flatMap((r) => (r.milestones ?? []).map((m) => ({ repo: r.slug, number: m.number, title: m.title, url: m.url })))
    // The issues in view on the Dependencies tab: ready and stuck, through the milestone filter.
    // Stuck is computed over every repo in the answer, not only the chosen ones.
    const { ready, stuck } = depsSplit(repos, graph, selected, milestoneSelected)
    return {
      counts: {
        deps: ready.length + stuck.length,
        milestones: rows.length,
        status: statusBoard(inView, graph, milestoneSelected, waitsSelected).open,
      } satisfies Record<ViewId, number>,
      // Milestones that get a colour, per view: Dependencies and Status share the milestones of the
      // repos in view, Milestones its rows. The colour itself depends on repo place and number only,
      // so it does not change while the filter narrows.
      inViewMilestones: {
        deps: statusMilestones,
        milestones: rows.map((m) => ({ repo: m.repo, number: m.number, title: m.title, url: m.url })),
        status: statusMilestones,
      } satisfies Record<ViewId, Array<{ repo: string; number: number; title: string; url: string }>>,
    }
  }, [repos, graph, selected, milestoneSelected, waitsSelected])
  const prefix = selected.size > 1
  const shown = derived.inViewMilestones[prefs.view]
  const colors = useMemo(() => assignColors(shown, slugs), [shown, slugs])

  const update = (next: typeof prefs) => {
    setPrefs(next)
    savePrefs(next)
  }
  const storeMilestones = (set: ReadonlySet<string>) => {
    // Only the switched-off ones are stored, so milestones that appear later start on. A click
    // changes only keys of repos in the answer; the keys of other repos stay as they were.
    const inAnswer = (k: string) => k === MILESTONE_FILTER_BACKLOG || repos.some((r) => k.startsWith(`${r.slug}#`))
    const kept = prefs.hiddenMilestones.filter((k) => !inAnswer(k))
    update({ ...prefs, hiddenMilestones: [...kept, ...msKeys.filter((k) => !set.has(k))] })
  }
  const toggleMilestone = (key: string) => {
    const set = new Set(milestoneSelected)
    if (set.has(key)) set.delete(key)
    else set.add(key)
    storeMilestones(set)
  }
  const milestoneChips = [
    ...derived.inViewMilestones.status.map((m) => ({
      key: milestoneKey(m.repo, m.number),
      label: prefix ? `${m.repo} · ${m.title}` : m.title,
      color: colors.get(milestoneKey(m.repo, m.number)) ?? NO_MILESTONE_COLOR,
    })),
    { key: MILESTONE_FILTER_BACKLOG, label: 'Without milestone', color: NO_MILESTONE_COLOR },
  ]
  // Select all and Select none change only the options in view: a hidden repo keeps its choices.
  const allMilestones = (on: boolean) => {
    const set = new Set(milestoneSelected)
    for (const c of milestoneChips) {
      if (on) set.add(c.key)
      else set.delete(c.key)
    }
    storeMilestones(set)
  }

  // All on is stored as null, as on first load.
  const storeWaits = (set: ReadonlySet<WaitKind>) => {
    const next = WAIT_ORDER.filter((k) => set.has(k))
    update({ ...prefs, waits: next.length === WAIT_ORDER.length ? null : next })
  }
  const toggleWaits = (kind: WaitKind) => {
    const set = new Set(waitsSelected)
    if (set.has(kind)) set.delete(kind)
    else set.add(kind)
    storeWaits(set)
  }

  // planMove needs every milestone of the repo in its current priority order, so the rows are
  // built from the unfiltered repo, independent of what the view shows.
  const onMove = (row: MilestoneRow, dir: 'up' | 'down') => {
    const own = priorityOrder(sortMilestoneRows(milestoneRows(repos.filter((r) => r.slug === row.repo), graph)))
    const changes = planMove(own, row.repo, row.number, dir)
    if (changes !== null && changes.length > 0) ranks.mutate({ repo: row.repo, changes })
  }
  const hasController = [...graph.nodes.values()].some((n) => n.controller && selected.has(n.repo))
  const pendingRepos = new Set(slugs.filter(ranks.isPending))

  const props = { graph, repos, selected, colors, order: prefs.msOrder, blockOrder: prefs.blockOrder, backlogOpen: prefs.backlogOpen,
    onBacklogOpen: (backlogOpen: boolean) => update({ ...prefs, backlogOpen }), depsOrder: prefs.depsOrder, onMove, pendingRepos, milestoneFilter: milestoneSelected, waitFilter: waitsSelected,
    // Status shows no legend, so nothing is dimmed there; the choice waits for the other views.
    highlight: prefs.view === 'status' ? null : highlight, search: search.q, forceOpen: search.forceOpen }
  const empty = data !== undefined && slugs.length === 0
  const pending = !repos.some((r) => selected.has(r.slug)) && !sourcesSettled(sources, selected)
  const View = prefs.view === 'deps' ? DepsView : prefs.view === 'milestones' ? MilestonesView : StatusView
  return (
    <div className="w-full">
      <Panel id="priorities" title="Priorities" icon={ListOrdered} error={error} loading={isPending && !error}>
        {empty && <EmptyState what="No repos configured." next="Add repos under [dispatch] in host.toml, then reload the page." />}
        {data !== undefined && !empty && (
          <>
            <Toolbar
              view={prefs.view}
              onView={(view) => update({ ...prefs, view })}
              counts={derived.counts}
              repos={slugs}
              selected={selected}
              onToggleRepo={toggleRepo}
              onAllRepos={(on) => setAllRepos(slugs, on)}
              milestoneChips={milestoneChips}
              milestoneSelected={milestoneSelected}
              onToggleMilestone={toggleMilestone}
              onAllMilestones={allMilestones}
              msOrder={prefs.msOrder}
              onMsOrder={(msOrder) => update({ ...prefs, msOrder })}
              blockOrder={prefs.blockOrder}
              onBlockOrder={(blockOrder) => update({ ...prefs, blockOrder })}
              depsOrder={prefs.depsOrder}
              onDepsOrder={(depsOrder) => update({ ...prefs, depsOrder })}
              highlight={highlight}
              onHighlight={(h) => setHighlight(h === highlight ? null : h)}
              hasController={hasController}
              waitsSelected={waitsSelected}
              onToggleWaits={toggleWaits}
              onAllWaits={(on) => storeWaits(new Set(on ? WAIT_ORDER : []))}
              search={search.raw}
              onSearch={search.setRaw}
              onSearchEscape={search.onEscape}
            />
            <SearchCount totals={search.totals} />
            <SourceNotices sources={sources} requested={selected} />
            {ranks.error !== null && (
              <p role="alert" className="text-sm font-medium text-destructive">
                {ranks.error}
              </p>
            )}
            {selected.size === 0 ? (
              <EmptyState what="No repo selected." next="Pick a repo in the toolbar to see its issues." />
            ) : pending ? (
              <EmptyState {...PENDING} />
            ) : search.noMatch ? (
              <EmptyState {...searchEmpty(search.raw, repos, selected)} />
            ) : (
              <View {...props} />
            )}
          </>
        )}
      </Panel>
    </div>
  )
}

// The line under the toolbar that says how much of the view the term finds. The region is there
// without a term too, so a screen reader hears the first count (UI-27).
function SearchCount({ totals }: { totals: { found: number; total: number } | null }): JSX.Element {
  return (
    <p role="status" className="text-xs text-on-surface-variant">
      {totals === null ? '' : `${totals.found} of ${totals.total} found`}
    </p>
  )
}

// What the tab says when the term finds nothing in view: what was searched, what does not take part,
// and where the forge can be asked instead (UI-16).
function searchEmpty(raw: string, repos: Repo[], selected: ReadonlySet<string>) {
  const term = raw.trim()
  return {
    what: `Nothing found for "${term}" in ${[...selected].join(', ')}.`,
    next: 'Closed issues and repos switched off are not searched. Try another term, or search the forge itself.',
    links: forgeSearchLinks(repos, selected, term),
  }
}
