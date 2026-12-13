import { ListOrdered } from 'lucide-react'
import { type JSX, useMemo, useState } from 'react'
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
  withoutMilestone,
  type MilestoneRow,
} from '@/lib/priorities/derive'
import { planMove } from '@/lib/priorities/moves'
import { assignColors, NO_MILESTONE_COLOR } from '@/lib/priorities/palette'
import { loadPrefs, savePrefs, type ViewId } from '@/lib/priorities/prefs'
import { DepsView } from './DepsView'
import { MilestonesView } from './MilestonesView'
import { Toolbar, type LegendItem } from './Toolbar'
import { BacklogView } from './BacklogView'
import { StatusView } from './StatusView'

export function PrioritiesTab(): JSX.Element {
  const { data, error, isPending } = usePriorities()
  const [prefs, setPrefs] = useState(loadPrefs)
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
  const graph = useMemo(() => buildGraph(repos, data?.runs ?? []), [repos, data])
  const derived = useMemo(() => {
    const inView = repos.filter((r) => selected.has(r.slug))
    const rows = milestoneRows(inView, graph)
    const unassigned = withoutMilestone(inView, graph).filter((r) => selected.has(r.node.repo))
    // The issues in view on the Dependencies tab: in the graph, or in the Blocked external block.
    const { related, blockedExternal } = depsInView(inView, graph, selected)
    const nodes = [...related, ...blockedExternal]
    return {
      // Issues without a milestone in view: nodes in the graph, every row of the backlog view.
      hasUnassigned: {
        deps: nodes.some((n) => !n.milestone),
        milestones: false,
        backlog: unassigned.length > 0,
        status: false,
      } satisfies Record<ViewId, boolean>,
      counts: {
        deps: nodes.length,
        milestones: rows.length,
        backlog: unassigned.length,
        status: statusBoard(inView, graph, milestoneSelected).open,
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
  }, [repos, graph, selected, milestoneSelected])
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

  const toggleMilestone = (key: string) => {
    const set = new Set(milestoneSelected)
    if (set.has(key)) set.delete(key)
    else set.add(key)
    const next = msKeys.filter((k) => set.has(k))
    // All on is stored as null so milestones that appear later start on.
    update({ ...prefs, milestones: next.length === msKeys.length ? null : next })
  }
  const milestoneChips = [
    ...derived.inViewMilestones.status.map((m) => ({
      key: milestoneKey(m.repo, m.number),
      label: prefix ? `${m.repo} · ${m.title}` : m.title,
      color: colors.get(milestoneKey(m.repo, m.number)) ?? NO_MILESTONE_COLOR,
    })),
    { key: MILESTONE_FILTER_BACKLOG, label: 'Without milestone', color: NO_MILESTONE_COLOR },
  ]

  const legend: LegendItem[] = [...colors.keys()].map((key) => {
    const m = shown.find((x) => `${x.repo}#m${x.number}` === key) as (typeof shown)[number]
    return { key, label: prefix ? `${m.repo} · ${m.title}` : m.title, color: colors.get(key) as string, url: m.url }
  })
  if (derived.hasUnassigned[prefs.view]) legend.push({ key: 'none', label: 'Without milestone', color: NO_MILESTONE_COLOR })

  // planMove needs every milestone of the repo in its current priority order, so the rows are
  // built from the unfiltered repo, independent of what the view shows.
  const onMove = (row: MilestoneRow, dir: 'up' | 'down') => {
    const own = priorityOrder(sortMilestoneRows(milestoneRows(repos.filter((r) => r.slug === row.repo), graph)))
    const changes = planMove(own, row.repo, row.number, dir)
    if (changes !== null && changes.length > 0) ranks.mutate({ repo: row.repo, changes })
  }
  const pendingRepos = new Set(slugs.filter(ranks.isPending))

  const props = { graph, repos, selected, colors, order: prefs.msOrder, depsOrder: prefs.depsOrder, onMove, pendingRepos, milestoneFilter: milestoneSelected }
  const empty = data !== undefined && repos.length === 0
  const View = prefs.view === 'deps' ? DepsView : prefs.view === 'milestones' ? MilestonesView : prefs.view === 'backlog' ? BacklogView : StatusView
  return (
    <div className="w-full">
      <Panel id="priorities" title="Priorities" icon={ListOrdered} tone="navy" error={error} loading={isPending && !error}>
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
              legend={legend}
              milestoneChips={milestoneChips}
              milestoneSelected={milestoneSelected}
              onToggleMilestone={toggleMilestone}
              msOrder={prefs.msOrder}
              onMsOrder={(msOrder) => update({ ...prefs, msOrder })}
              depsOrder={prefs.depsOrder}
              onDepsOrder={(depsOrder) => update({ ...prefs, depsOrder })}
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
