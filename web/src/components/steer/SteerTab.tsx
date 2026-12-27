import { Fragment, useState, type JSX } from 'react'
import type { LevelRepo, SteerEntry, SteerMachine, SteerMachineCount, SteerOutputBody, SteerReport, SteerRow } from '@/api/lighthouse'
import { EmptyState } from '@/components/EmptyState'
import { roleClass } from '@/components/role'
import { SettingsPanel } from '@/components/steer/SettingsPanel'
import { ApiError, RELOAD, SERVER_DOWN } from '@/lib/api'
import { formatSentAge } from '@/lib/format'
import { useNow } from '@/lib/now'
import { useLevelRepos, useSteer } from '@/lib/queries'
import { confirmTabSwitch } from '@/lib/unsavedGuard'

function errorText(err: unknown): string {
  if (err instanceof ApiError) return `Steer unavailable: ${err.detail === '' ? `HTTP ${err.status}` : err.detail}${RELOAD}`
  return SERVER_DOWN
}

const LOG = 'log'
const BASE = 'base'
const NONE = '—'
const INPUT = 'min-h-6 rounded-md border bg-background px-2 py-1 pointer-coarse:min-h-11'
const COLUMNS = 5

// The ⚠ of a machine whose last sent is older than the stale age; the age itself is in the text
// beside it (UI-04).
function StaleMark(): JSX.Element {
  return (
    <span className={`rounded px-1 ${roleClass('wait')}`}>
      <span role="img" aria-label="stale">
        ⚠
      </span>
    </span>
  )
}

// "last sent 2h ago", with ⚠ when stale, or "never sent"; nothing for this machine, which has no
// last sent of its own.
function SentText({ machine, now }: { machine: SteerMachine; now: number }): JSX.Element | null {
  if (machine.own) return null
  if (machine.last_sent === null) return <>never sent</>
  const age = formatSentAge((now - new Date(machine.last_sent).getTime()) / 1000)
  return (
    <span className="whitespace-nowrap">
      {`last sent ${age} ago`}
      {machine.stale && (
        <>
          {' '}
          <StaleMark />
        </>
      )}
    </span>
  )
}

function MachineLine({ machines, now }: { machines: SteerMachine[]; now: number }): JSX.Element {
  return (
    <div className="space-y-1">
      <h3 id="steer-machines" className="text-sm font-medium">
        Machines
      </h3>
      <ul aria-labelledby="steer-machines" className="flex flex-wrap gap-x-6 gap-y-1 text-sm">
        {machines.map((m) => (
          <li key={m.name}>
            {`${m.name} · `}
            {m.own ? 'this machine' : <SentText machine={m} now={now} />}
          </li>
        ))}
      </ul>
    </div>
  )
}

// One machine of a row: "<machine> <n> · last sent …", or "<machine> no lines", never 0.
function MachineCount({ mc, machine, now }: { mc: SteerMachineCount; machine: SteerMachine | undefined; now: number }): JSX.Element {
  if (mc.count === null) return <li className="text-on-surface-variant">{`${mc.machine} no lines`}</li>
  const sent = machine === undefined || machine.own ? null : <SentText machine={machine} now={now} />
  return (
    <li>
      <span className="tabular-nums">{`${mc.machine} ${mc.count}`}</span>
      {sent !== null && (
        <>
          {' · '}
          {sent}
        </>
      )}
    </li>
  )
}

// The log of all machines: the stand here first, then one line per machine that sent lines for this
// repo. — only when no machine sent lines for this component and the stand here is not log, so
// no lines shows only beside a machine whose silence differs from another's.
function LogCell({ row, machines, now }: { row: SteerRow; machines: SteerMachine[]; now: number }): JSX.Element {
  const log = row.log ?? []
  if (!log.some((mc) => mc.count !== null) && row.stand !== LOG) return <>{NONE}</>
  return (
    <ul className="space-y-0.5">
      <li>{`${row.stand} (here)`}</li>
      {log.map((mc) => (
        <MachineCount key={mc.machine} mc={mc} machine={machines.find((m) => m.name === mc.machine)} now={now} />
      ))}
    </ul>
  )
}

function catchesText(row: SteerRow): string {
  if (row.kind === BASE) return NONE
  return row.catches === null ? 'not measured' : String(row.catches)
}

function entriesLabel(n: number): string {
  return n === 1 ? '1 entry' : `${n} entries`
}

function Entries({ row, id }: { row: SteerRow; id: string }): JSX.Element {
  const entries: SteerEntry[] = row.entries ?? []
  return (
    <div id={id} className="space-y-2 py-2">
      {row.entries_total > entries.length && <p className="text-sm text-on-surface-variant">{`Newest ${entries.length} of ${row.entries_total}`}</p>}
      <div className="overflow-x-auto">
        <table aria-label={`Entries of ${row.name}`} className="w-full text-sm">
          <thead>
            <tr className="text-left">
              <th scope="col" className="pr-3">
                Component
              </th>
              <th scope="col" className="pr-3">
                Machine
              </th>
              <th scope="col" className="pr-3">
                Time
              </th>
              <th scope="col">Line</th>
            </tr>
          </thead>
          <tbody>
            {entries.map((e, i) => (
              <tr key={`${e.machine}-${e.at}-${i}`} className="border-t border-outline-variant align-top">
                <td className="pr-3">{e.component}</td>
                <td className="pr-3">{e.machine}</td>
                <td className="whitespace-nowrap pr-3 tabular-nums">
                  <time dateTime={e.at}>{e.at}</time>
                </td>
                <td className="break-words">{e.line}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

function Row({ row, machines, now }: { row: SteerRow; machines: SteerMachine[]; now: number }): JSX.Element {
  const [open, setOpen] = useState(false)
  const id = `steer-entries-${row.kind}-${row.name}`
  const hasEntries = row.entries_total > 0
  return (
    <Fragment>
      <tr className="border-t border-outline-variant align-top">
        <th scope="row" className="py-2 pr-3 text-left font-medium">
          {row.name}
        </th>
        <td className="py-2 pr-3">{row.stand}</td>
        <td className="py-2 pr-3">
          <LogCell row={row} machines={machines} now={now} />
          {hasEntries && (
            <button
              type="button"
              aria-expanded={open}
              aria-controls={open ? id : undefined}
              onClick={() => setOpen(!open)}
              className="-ml-2 mt-1 min-h-6 rounded-full px-2 text-on-surface-variant hover:bg-surface-container hover:text-on-surface pointer-coarse:min-h-11"
            >
              {`${open ? '▾ hide' : '▸ show'} ${entriesLabel(row.entries_total)}`}
            </button>
          )}
        </td>
        <td className={`whitespace-nowrap py-2 pr-3 ${row.catches === null ? 'text-on-surface-variant' : 'text-right tabular-nums'}`}>{catchesText(row)}</td>
        <td className="py-2">{row.prevents}</td>
      </tr>
      {open && (
        <tr>
          <td colSpan={COLUMNS}>
            <Entries row={row} id={id} />
          </td>
        </tr>
      )}
    </Fragment>
  )
}

function SteerTable({ rows, machines, now }: { rows: SteerRow[]; machines: SteerMachine[]; now: number }): JSX.Element {
  return (
    <div role="region" aria-label="Steer table" className="overflow-x-auto">
      <table aria-label="Components" className="w-full text-sm">
        <thead>
          <tr className="text-left">
            <th scope="col" className="pr-3">
              Component
            </th>
            <th scope="col" className="pr-3">
              Stand
            </th>
            <th scope="col" className="min-w-64 pr-3">
              Log (all machines)
            </th>
            <th scope="col" className="pr-3">
              Catches
            </th>
            <th scope="col">Prevents</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <Row key={`${r.kind}-${r.name}`} row={r} machines={machines} now={now} />
          ))}
        </tbody>
      </table>
    </div>
  )
}

function ReportView({ report, repo }: { report: SteerReport; repo: string }): JSX.Element {
  const now = useNow()
  if (!report.installed) return <EmptyState what={`No level installed in ${repo}`} next="Run `lighthouse init` in that repo to install one." />
  const machines = report.machines ?? []
  const rows = report.rows ?? []
  const notes = report.notes ?? []
  return (
    <div className="space-y-4">
      <p>
        <span className="font-medium">{`Level ${report.level}`}</span>
        <span className="text-on-surface-variant">{` · ${report.level_source}`}</span>
      </p>
      <MachineLine machines={machines} now={now} />
      {rows.length === 0 ? (
        <EmptyState what="No component in this level" next="Check lighthouse.toml of that repo for its level." />
      ) : (
        <SteerTable rows={rows} machines={machines} now={now} />
      )}
      {notes.length > 0 && (
        <ul aria-label="Notes" className="space-y-1 text-sm text-on-surface-variant">
          {notes.map((n) => (
            <li key={n}>{n}</li>
          ))}
        </ul>
      )}
    </div>
  )
}

// Another repo unmounts the settings panel, so an unsaved edit asks first, as a tab switch does;
// a refusal keeps the select on the current repo.
function RepoPicker({ list, repo, onPick }: { list: LevelRepo[]; repo: string; onPick: (repo: string) => void }): JSX.Element {
  const pick = (next: string) => {
    if (confirmTabSwitch()) onPick(next)
  }
  return (
    <div className="flex flex-wrap gap-3">
      <label htmlFor="steer-repo" className="flex flex-col text-sm">
        Repo
        <select id="steer-repo" className={INPUT} value={repo} onChange={(e) => pick(e.target.value)}>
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

// What the chosen repo shows: its reason when unavailable, else its report.
function RepoBody({ current, steer, loading }: { current: LevelRepo; steer: SteerOutputBody | undefined; loading: boolean }): JSX.Element | null {
  if (!current.available) return <p>{current.reason}</p>
  if (loading) return <p>Loading…</p>
  if (steer === undefined) return null
  if (!steer.available) return <p>{steer.reason}</p>
  if (steer.report === null) return <EmptyState what={`No report for ${current.repo}`} next="Reload the page; if it stays empty, run `lighthouse steer --json` in that repo." />
  return <ReportView report={steer.report} repo={current.repo} />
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

export function SteerTab(): JSX.Element {
  const repos = useLevelRepos()
  const [picked, setPicked] = useState('')
  const list = repos.data ?? []
  const repo = firstRepo(list, picked)
  const current = list.find((r) => r.repo === repo)
  const steer = useSteer(current?.available === true ? repo : '')
  const failure = repos.error ?? steer.error
  return (
    <section aria-label="Steer" className="space-y-6">
      <h2 className="text-lg font-semibold">Steer</h2>
      <p className="text-on-surface-variant">Per component: its stand, what it logged on every machine, what it catches and what it prevents. Below it, the settings of the repo.</p>
      <RepoStatus failure={failure} loading={repos.isPending} empty={repos.data !== undefined && list.length === 0} />
      {list.length > 0 && <RepoPicker list={list} repo={repo} onPick={setPicked} />}
      {current && <RepoBody current={current} steer={steer.data} loading={steer.isPending} />}
      {current && <SettingsPanel key={current.repo} repo={current.repo} />}
    </section>
  )
}
