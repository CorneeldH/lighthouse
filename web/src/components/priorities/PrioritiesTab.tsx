import { ListOrdered } from 'lucide-react'
import { type JSX, useEffect, useMemo, useState } from 'react'
import { EmptyState } from '@/components/EmptyState'
import { Panel } from '@/components/Panel'
import { useMilestoneRanks, usePriorities } from '@/lib/queries'
import {
  buildGraph,
  depsInView,
  MILESTONE_FILTER_BACKLOG,
  milestoneKey,
  milestoneRows,
  priorityOrder,
  sortMilestoneRows,
  statusBoard,
  WAIT_ORDER,
  withoutMilestone,
  type MilestoneRow,
  type WaitKind,
} from '@/lib/priorities/derive'
import type { Highlight } from '@/lib/priorities/highlight'
import { planMove } from '@/lib/priorities/moves'
import { assignColors, NO_MILESTONE_COLOR } from '@/lib/priorities/palette'
import { loadPrefs, savePrefs, type ViewId } from '@/lib/priorities/prefs'
import { DepsView } from './DepsView'
import { MilestonesView } from './MilestonesView'
import { Toolbar } from './Toolbar'
import { BacklogView } from './BacklogView'
import { StatusView } from './StatusView'

export function PrioritiesTab(): JSX.Element {
  const { data, error, isPending } = usePriorities()
  const [prefs, setPrefs] = useState(loadPrefs)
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
  const repos = useMemo(() => data?.repos ?? [], [data])
  const slugs = useMemo(() => repos.map((r) => r.slug), [repos])
  // null = every repo on; a stored slug that no longer exists is ignored.
  const selected = useMemo(
    () => {
      const valid = prefs.repos === null ? [] : slugs.filter((s) => prefs.repos?.includes(s))
      return new Set(valid.length === 0 && prefs.repos?.length !== 0 ? slugs : valid)
    },
    [prefs.repos, slugs],
  )
  // Every open milestone of every repo (also hidden ones) plus the backlog key: a hidden repo
  // keeps its choices. null = all on; a stored key that no longer exists is ignored.
  const msKeys = useMemo(
    () => [
      ...repos.flatMap((r) => (r.milestones ?? []).map((m) => milestoneKey(r.slug, m.number))),
      MILESTONE_FILTER_BACKLOG,
    ],
    [repos],
  )
  const milestoneSelected = useMemo(() => {
    const valid = prefs.milestones === null ? [] : msKeys.filter((k) => prefs.milestones?.includes(k))
    return new Set(valid.length === 0 && prefs.milestones?.length !== 0 ? msKeys : valid)
  }, [prefs.milestones, msKeys])
  // null = every kind on.
  const waitsSelected = useMemo(() => new Set<WaitKind>(prefs.waits ?? WAIT_ORDER), [prefs.waits])
  const graph = useMemo(() => buildGraph(repos, data?.runs ?? []), [repos, data])
  const derived = useMemo(() => {
    const inView = repos.filter((r) => selected.has(r.slug))
    const rows = milestoneRows(inView, graph)
    const unassigned = withoutMilestone(inView, graph).filter((r) => selected.has(r.node.repo))
    // The issues in view on the Dependencies tab: in the graph, or in the Blocked external block.
    const { related, blockedExternal } = depsInView(inView, graph, selected)
    const nodes = [...related, ...blockedExternal]
    return {
      counts: {
        deps: nodes.length,
        milestones: rows.length,
        backlog: unassigned.length,
        status: statusBoard(inView, graph, milestoneSelected, waitsSelected).open,
      } satisfies Record<ViewId, number>,
      // Milestones that get a colour, per view: nodes shown in the graph, the rows shown, the
      // closed milestones named on the rows without an open milestone.
      inViewMilestones: {
        deps: nodes.flatMap((n) => (n.milestone ? [{ repo: n.repo, number: n.milestone.number, title: n.milestone.title, url: n.milestone.url }] : [])),
        milestones: rows.map((m) => ({ repo: m.repo, number: m.number, title: m.title, url: m.url })),
        backlog: unassigned.flatMap((r) =>
          r.node.milestone ? [{ repo: r.node.repo, number: r.node.milestone.number, title: r.node.milestone.title, url: r.node.milestone.url }] : [],
        ),
        status: inView.flatMap((r) => (r.milestones ?? []).map((m) => ({ repo: r.slug, number: m.number, title: m.title, url: m.url }))),
      } satisfies Record<ViewId, Array<{ repo: string; number: number; title: string; url: string }>>,
    }
  }, [repos, graph, selected, milestoneSelected, waitsSelected])
  const prefix = selected.size > 1
  const shown = derived.inViewMilestones[prefs.view]
  const colors = useMemo(() => assignColors(shown), [shown])

  const update = (next: typeof prefs) => {
    setPrefs(next)
    savePrefs(next)
  }
  const toggleRepo = (slug: string) => {
    const set = new Set(selected)
    if (set.has(slug)) set.delete(slug)
    else set.add(slug)
    update({ ...prefs, repos: slugs.filter((s) => set.has(s)) })
  }
  // All on is stored as null, as on first load; none is an empty list.
  const allRepos = (on: boolean) => update({ ...prefs, repos: on ? null : [] })

  const storeMilestones = (set: ReadonlySet<string>) => {
    const next = msKeys.filter((k) => set.has(k))
    // All on is stored as null so milestones that appear later start on.
    update({ ...prefs, milestones: next.length === msKeys.length ? null : next })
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
  const pendingRepos = new Set(slugs.filter(ranks.isPending))

  const props = { graph, repos, selected, colors, order: prefs.msOrder, depsOrder: prefs.depsOrder, onMove, pendingRepos, milestoneFilter: milestoneSelected, waitFilter: waitsSelected,
    // Status shows no legend, so nothing is dimmed there; the choice waits for the other views.
    highlight: prefs.view === 'status' ? null : highlight }
  const empty = data !== undefined && repos.length === 0
  const View = prefs.view === 'deps' ? DepsView : prefs.view === 'milestones' ? MilestonesView : prefs.view === 'backlog' ? BacklogView : StatusView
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
              onAllRepos={allRepos}
              milestoneChips={milestoneChips}
              milestoneSelected={milestoneSelected}
              onToggleMilestone={toggleMilestone}
              onAllMilestones={allMilestones}
              msOrder={prefs.msOrder}
              onMsOrder={(msOrder) => update({ ...prefs, msOrder })}
              depsOrder={prefs.depsOrder}
              onDepsOrder={(depsOrder) => update({ ...prefs, depsOrder })}
              highlight={highlight}
              onHighlight={(h) => setHighlight(h === highlight ? null : h)}
              waitsSelected={waitsSelected}
              onToggleWaits={toggleWaits}
              onAllWaits={(on) => storeWaits(new Set(on ? WAIT_ORDER : []))}
            />
            {ranks.error !== null && (
              <p role="alert" className="text-sm font-medium text-destructive">
                {ranks.error}
              </p>
            )}
            {selected.size === 0 ? <EmptyState what="No repo selected." next="Pick a repo in the toolbar to see its issues." /> : <View {...props} />}
          </>
        )}
      </Panel>
    </div>
  )
}
