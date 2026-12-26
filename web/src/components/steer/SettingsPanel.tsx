import { useState, type JSX } from 'react'
import type { BranchState, PRInfo, Row, SettingRequest, Settings } from '@/api/lighthouse'
import { ExternalLink } from '@/components/ExternalLink'
import { ApiError, RELOAD, SERVER_DOWN } from '@/lib/api'
import { useSaveSetting, useSettings, useSettingsRound } from '@/lib/queries'
import { changesText, localChanges, type Edit } from '@/lib/settings'
import { useUnsavedGuard } from '@/lib/unsavedGuard'
import { BUTTON, TONAL } from '../buttonStyles'
import { SettingsRow, type EditProps } from './SettingsRow'

// The settings of one repo in three layers (spec of #873, UI in Steer). A change to
// lighthouse.toml or the stand lands on the settings branch and becomes a PR; a change to
// host.toml is written directly on this machine.

const LAYERS = [
  { layer: 'lighthouse.toml', name: 'Layer: lighthouse.toml' },
  { layer: 'stand', name: 'Layer: component stand' },
  { layer: 'host.toml', name: 'Layer: host.toml (this machine)' },
] as const

const HOST = 'host.toml'
const PRIMARY = `${BUTTON} bg-primary text-on-primary hover:opacity-90 enabled:active:opacity-80`
const DISCARD = `${TONAL} text-error-mark`
const PACK_NOTE_ID = 'settings-pack-note'
const RESTART = ' serve reads some keys only at start: restart serve if the change does not show.'

function failText(what: string, err: unknown): string {
  if (err instanceof ApiError) return `${what}: ${err.detail === '' ? `HTTP ${err.status}` : err.detail}${RELOAD}`
  return SERVER_DOWN
}

// The reason the pack proof refuses a PR; '' when it passed or is not known yet.
function packBlock(b: BranchState): string {
  return b.pack_ok ? '' : b.pack_reason
}

function PRBadge({ pr }: { pr: PRInfo | null }): JSX.Element | null {
  if (pr === null) return null
  const text = `PR #${pr.number} ${pr.state.toLowerCase()}`
  return pr.url === '' ? <span className="text-sm">{text}</span> : <ExternalLink href={pr.url}>{text}</ExternalLink>
}

function LayerTable({ name, rows, props }: { name: string; rows: Row[]; props: EditProps }): JSX.Element {
  return (
    <div className="overflow-x-auto">
      <table aria-label={name} className="w-full text-sm sm:table-fixed">
        <caption className="pb-1 text-left font-medium">{name}</caption>
        <thead>
          <tr className="text-left text-on-surface-variant">
            <th scope="col" className="pr-3 font-normal sm:w-1/3">
              Setting
            </th>
            <th scope="col" className="pr-3 font-normal sm:w-1/4">
              Active
            </th>
            <th scope="col" className="pr-3 font-normal">
              Proposed
            </th>
            <th scope="col" className="text-right font-normal sm:w-20">
              Change
            </th>
          </tr>
        </thead>
        {rows.map((r) => (
          <SettingsRow key={r.key} row={r} {...props} locked={props.locked && r.layer !== HOST} />
        ))}
      </table>
    </div>
  )
}

// What the round bar says before its buttons: the changes waiting for a PR, or, after the PR
// merged or closed, that the next change starts a new round (the server refuses Make PR then).
function roundText(pr: PRInfo | null, n: number): string {
  if (pr === null) return changesText(n)
  return `PR #${pr.number} is ${pr.state.toLowerCase()}: a change starts a new round.`
}

// Make PR, disabled while busy or while the pack proof refuses it, with the reason as description.
function MakePRButton({ blocked, busy, onClick }: { blocked: string; busy: boolean; onClick: () => void }): JSX.Element {
  return (
    <button type="button" className={PRIMARY} disabled={blocked !== '' || busy} aria-describedby={blocked === '' ? undefined : PACK_NOTE_ID} onClick={onClick}>
      Make PR
    </button>
  )
}

// Make PR and Discard for a settings branch without a PR; Discard alone for a branch whose PR
// merged or closed. A branch with an open PR has no bar: its PR is the link in the heading.
function RoundBar({ s, blocked }: { s: Settings; blocked: string }): JSX.Element | null {
  const { pr, discard } = useSettingsRound(s.repo)
  const b = s.branch
  const ended = b.pr ?? null
  if (!b.exists || ended?.state === 'OPEN') return null
  const n = localChanges(s)
  const confirmDiscard = () => {
    if (window.confirm(`Discard the settings branch ${b.name} with ${n === 1 ? '1 change' : `${n} changes`}?`)) discard.mutate()
  }
  const busy = pr.isPending || discard.isPending
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-3">
        <span className="text-sm">{roundText(ended, n)}</span>
        {ended === null && <MakePRButton blocked={blocked} busy={busy} onClick={() => pr.mutate()} />}
        <button type="button" className={DISCARD} disabled={busy} onClick={confirmDiscard}>
          Discard
        </button>
      </div>
      {pr.error !== null && <p role="alert">{failText('Make PR failed', pr.error)}</p>}
      {discard.error !== null && <p role="alert">{failText('Discard failed', discard.error)}</p>}
    </div>
  )
}

function Layers({ s, props }: { s: Settings; props: EditProps }): JSX.Element {
  const rows = s.rows ?? []
  const layers = LAYERS.filter((l) => rows.some((r) => r.layer === l.layer))
  if (layers.length === 0) return <p>No settings to show. Check that lighthouse.toml and host.toml are readable, then reload.</p>
  return (
    <>
      {layers.map((l) => (
        <LayerTable key={l.layer} name={l.name} rows={rows.filter((r) => r.layer === l.layer)} props={props} />
      ))}
    </>
  )
}

function useEditor(repo: string) {
  const [edit, setEdit] = useState<Edit | null>(null)
  const [notice, setNotice] = useState('')
  const save = useSaveSetting()
  useUnsavedGuard(edit !== null && edit.value !== edit.initial)
  const onSave = (row: Row, value: unknown) => {
    setNotice('')
    save.mutate(
      { repo, layer: row.layer as SettingRequest['layer'], key: row.key, value },
      {
        onSuccess: () => {
          setEdit(null)
          setNotice(row.layer === HOST ? `Saved ${row.key} in host.toml.${RESTART}` : `Saved ${row.key} on the settings branch.`)
        },
      },
    )
  }
  return { edit, setEdit, notice, onSave, saving: save.isPending, error: save.error }
}

function Body({ s }: { s: Settings }): JSX.Element {
  const editor = useEditor(s.repo)
  const blocked = packBlock(s.branch)
  const props: EditProps = { edit: editor.edit, locked: blocked !== '', saving: editor.saving, onEdit: editor.setEdit, onSave: editor.onSave }
  return (
    <>
      {!s.available && <p>{s.reason}</p>}
      {blocked !== '' && <p id={PACK_NOTE_ID} className="text-sm">{`No change to the repo from here: ${blocked}`}</p>}
      <Layers s={s} props={props} />
      {editor.error !== null && <p role="alert">{failText('Save failed', editor.error)}</p>}
      <p role="status" aria-label="Settings status" className="text-sm text-on-surface-variant">
        {editor.notice}
      </p>
      <RoundBar s={s} blocked={blocked} />
    </>
  )
}

export function SettingsPanel({ repo }: { repo: string }): JSX.Element {
  const q = useSettings(repo)
  return (
    <section aria-labelledby="settings-heading" aria-busy={q.isPending} className="space-y-4">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h3 id="settings-heading" className="text-base font-semibold">{`Settings — ${repo}`}</h3>
        {q.data && <PRBadge pr={q.data.branch.pr ?? null} />}
      </div>
      {q.isPending && <p>Loading settings…</p>}
      {q.error !== null && <p role="alert">{failText('Settings unavailable', q.error)}</p>}
      {q.data && <Body s={q.data} />}
    </section>
  )
}
