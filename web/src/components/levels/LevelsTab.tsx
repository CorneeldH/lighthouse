import { useState, type JSX } from 'react'
import type { Component, LevelLogOutputBody, LevelRepo, LevelReport, LevelsOutputBody } from '@/api/lighthouse'
import { EmptyState } from '@/components/EmptyState'
import { ApiError, RELOAD, SERVER_DOWN } from '@/lib/api'
import { useLevelLog, useLevelRepos, useLevels } from '@/lib/queries'

function errorText(err: unknown): string {
  if (err instanceof ApiError) return `Levels unavailable: ${err.detail === '' ? `HTTP ${err.status}` : err.detail}${RELOAD}`
  return SERVER_DOWN
}

const LOG = 'log'
const INPUT = 'min-h-6 rounded-md border bg-background px-2 py-1 pointer-coarse:min-h-11'

function ComponentTable({
  components,
  selected,
  onSelect,
}: {
  components: Component[]
  selected: string
  onSelect: (name: string) => void
}): JSX.Element {
  return (
    <div role="region" aria-label="Levels table" className="overflow-x-auto">
      <table className="w-full text-sm">
        <thead>
          <tr className="text-left">
            <th scope="col">Component</th>
            <th scope="col">Stand</th>
            <th scope="col" className="text-right">
              Count
            </th>
          </tr>
        </thead>
        <tbody>
          {components.map((c) => (
            <tr key={c.name} className="border-t border-outline-variant">
              <td>
                {c.stand === LOG ? (
                  <button
                    type="button"
                    aria-pressed={selected === c.name}
                    onClick={() => onSelect(c.name)}
                    className={`-ml-2 min-h-6 rounded-full px-2 underline pointer-coarse:min-h-11 ${selected === c.name ? 'bg-surface-container-high' : ''}`}
                  >
                    {c.name}
                  </button>
                ) : (
                  c.name
                )}
              </td>
              <td>{c.stand}</td>
              <td className="text-right tabular-nums">{c.stand === LOG && c.count !== undefined ? c.count : ''}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function LogLines({ log }: { log: LevelLogOutputBody }): JSX.Element {
  const entries = log.entries ?? []
  if (!log.available) return <p>{log.reason}</p>
  return (
    <div className="space-y-2">
      {log.total > entries.length && <p>{`Showing ${entries.length} of ${log.total}`}</p>}
      {entries.length === 0 ? (
        <EmptyState what="No lines in this period" next="Widen the since and until dates." />
      ) : (
        <div role="region" aria-label="Log lines table" className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left">
                <th scope="col">Time</th>
                <th scope="col">Line</th>
              </tr>
            </thead>
            <tbody>
              {entries.map((e, i) => (
                <tr key={`${e.at}-${i}`} className="border-t border-outline-variant">
                  <td className="whitespace-nowrap pr-3 align-top tabular-nums">{e.at}</td>
                  <td className="break-words">{e.line}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

function LogSection({
  repo,
  component,
  since,
  until,
  onSince,
  onUntil,
}: {
  repo: string
  component: string
  since: string
  until: string
  onSince: (v: string) => void
  onUntil: (v: string) => void
}): JSX.Element {
  const q = useLevelLog(repo, component, since, until)
  return (
    <section aria-label="Log" className="space-y-3">
      <h3 className="font-semibold">{`Log of ${component}`}</h3>
      <div className="flex flex-wrap gap-3">
        <label htmlFor="levels-since" className="flex flex-col text-sm">
          Since
          <input id="levels-since" type="date" className={INPUT} value={since} onChange={(e) => onSince(e.target.value)} />
        </label>
        <label htmlFor="levels-until" className="flex flex-col text-sm">
          Until
          <input id="levels-until" type="date" className={INPUT} value={until} onChange={(e) => onUntil(e.target.value)} />
        </label>
      </div>
      {q.error !== null && q.error !== undefined && <p role="alert">{errorText(q.error)}</p>}
      {q.isPending && <p>Loading…</p>}
      {q.data && <LogLines log={q.data} />}
    </section>
  )
}

function ReportView({
  report,
  repo,
  selected,
  onSelect,
}: {
  report: LevelReport
  repo: string
  selected: string
  onSelect: (name: string) => void
}): JSX.Element {
  if (!report.installed) return <EmptyState what={`No level installed in ${repo}`} next="Run `lighthouse init` in that repo to install one." />
  const components = report.components ?? []
  return (
    <div className="space-y-3">
      <p>
        <span className="font-medium">Level {report.level}</span>
        <span className="text-muted-foreground">{` · since ${report.since}`}</span>
      </p>
      <ComponentTable components={components} selected={selected} onSelect={onSelect} />
      {!components.some((c) => c.stand === LOG) && (
        <EmptyState what="No component on log" next="A component on log shows its count and lines here." />
      )}
    </div>
  )
}

function RepoPicker({
  list,
  repo,
  onPick,
}: {
  list: LevelRepo[]
  repo: string
  onPick: (repo: string) => void
}): JSX.Element {
  return (
    <div className="flex flex-wrap gap-3">
      <label htmlFor="levels-repo" className="flex flex-col text-sm">
        Repo
        <select id="levels-repo" className={INPUT} value={repo} onChange={(e) => onPick(e.target.value)}>
          {list.map((r) => (
            <option key={r.repo} value={r.repo}>
              {r.repo}
            </option>
          ))}
        </select>
      </label>
    </div>
  )
}

// What the chosen repo shows: its reason when unavailable, else the report of its level.
function RepoBody({
  current,
  levels,
  loading,
  component,
  onSelect,
}: {
  current: LevelRepo
  levels: LevelsOutputBody | undefined
  loading: boolean
  component: string
  onSelect: (name: string) => void
}): JSX.Element | null {
  if (!current.available) return <p>{current.reason}</p>
  if (loading) return <p>Loading…</p>
  if (levels === undefined) return null
  if (!levels.available) return <p>{levels.reason}</p>
  if (levels.report === null) return null
  return <ReportView report={levels.report} repo={current.repo} selected={component} onSelect={onSelect} />
}

function RepoStatus({ failure, loading, empty }: { failure: unknown; loading: boolean; empty: boolean }): JSX.Element {
  return (
    <>
      {failure !== null && failure !== undefined && <p role="alert">{errorText(failure)}</p>}
      {loading && <p>Loading…</p>}
      {empty && <EmptyState what="No repo configured" next="Set --repo or [dispatch] repos in host.toml, then restart serve." />}
    </>
  )
}

function firstRepo(list: LevelRepo[], picked: string): string {
  if (picked !== '') return picked
  return (list.find((r) => r.available) ?? list[0])?.repo ?? ''
}

export function LevelsTab(): JSX.Element {
  const repos = useLevelRepos()
  const [picked, setPicked] = useState('')
  const [component, setComponent] = useState('')
  const [since, setSince] = useState('')
  const [until, setUntil] = useState('')
  const list = repos.data ?? []
  const repo = firstRepo(list, picked)
  const levels = useLevels(repo, since)
  const current = list.find((r) => r.repo === repo)
  const failure = repos.error ?? levels.error
  return (
    <section aria-label="Levels" className="space-y-6">
      <h2 className="text-lg font-semibold">Levels</h2>
      <p className="text-muted-foreground">The logbook is per machine: serve shows only what hooks on this machine wrote.</p>
      <RepoStatus failure={failure} loading={repos.isPending} empty={repos.data !== undefined && list.length === 0} />
      {list.length > 0 && (
        <RepoPicker
          list={list}
          repo={repo}
          onPick={(r) => {
            setPicked(r)
            setComponent('')
          }}
        />
      )}
      {current && (
        <RepoBody current={current} levels={levels.data} loading={levels.isPending} component={component} onSelect={setComponent} />
      )}
      {component !== '' && (
        <LogSection repo={repo} component={component} since={since} until={until} onSince={setSince} onUntil={setUntil} />
      )}
    </section>
  )
}
