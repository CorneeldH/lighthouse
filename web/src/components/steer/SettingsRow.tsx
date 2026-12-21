import { Check, Hourglass, Pencil, X, type LucideIcon } from 'lucide-react'
import { useState, type JSX } from 'react'
import type { Row } from '@/api/lighthouse'
import { roleClass, type Role } from '@/components/role'
import { editText, formatValue, parseValue, rowId, type Edit } from '@/lib/settings'
import { confirmTabSwitch } from '@/lib/unsavedGuard'

// One row of the settings panel: the active value, a proposed value beside it with its state,
// and either the editor or the reason why the UI does not edit it.

const INT = 'int'
export const BUTTON = 'min-h-6 rounded-full px-3 py-1 text-sm font-medium transition-colors duration-(--duration-short) ease-(--easing-standard) disabled:cursor-not-allowed disabled:opacity-50 pointer-coarse:min-h-11'
export const TONAL = `${BUTTON} bg-surface-container-high text-on-surface hover:bg-surface-container enabled:active:bg-surface-container-low`
const TEXT_BUTTON = `${BUTTON} text-on-surface-variant hover:bg-surface-container hover:text-on-surface`
const FIELD = 'min-h-6 rounded-md border border-outline bg-surface px-2 py-1 text-sm aria-invalid:border-error-mark pointer-coarse:min-h-11'

// The marks of the spec (✎, ⧗, ✓) as icons: Geist has no ⧗. The words carry the state (UI-04).
const STATE_LABEL: Record<string, { Mark: LucideIcon; text: string; role: Role }> = {
  local: { Mark: Pencil, text: 'on the branch', role: 'act' },
  'pr-open': { Mark: Hourglass, text: 'PR open', role: 'wait' },
  merged: { Mark: Check, text: 'merged', role: 'done' },
  closed: { Mark: X, text: 'PR closed', role: 'neutral' },
}

// The proposed value beside the active one, with its state in words (UI-04).
function Proposed({ row }: { row: Row }): JSX.Element | null {
  const label = STATE_LABEL[row.state]
  if (label === undefined) return null
  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      <span className={`inline-flex items-center gap-1 rounded-full px-2 text-xs ${roleClass(label.role)}`}>
        <label.Mark aria-hidden className="size-3" />
        {label.text}
      </span>
      <span className="break-all">{formatValue(row.proposed)}</span>
    </span>
  )
}

function CopyButton({ text }: { text: string }): JSX.Element {
  const [copied, setCopied] = useState<'' | 'Copied' | 'Copy failed: select the command'>('')
  const copy = () => {
    navigator.clipboard.writeText(text).then(
      () => setCopied('Copied'),
      () => setCopied('Copy failed: select the command'),
    )
  }
  return (
    <>
      <button type="button" className={TONAL} onClick={copy}>
        Copy command
      </button>
      <span role="status" className="text-xs text-on-surface-variant">
        {copied}
      </span>
    </>
  )
}

// Why the UI does not edit the row, and the command that does when there is one.
function ReadOnly({ row }: { row: Row }): JSX.Element {
  return (
    <div className="space-y-1 text-on-surface-variant">
      <p>
        {row.reason}
        {row.key.endsWith('token_file') && ' · path only'}
      </p>
      {row.cli !== '' && (
        <div className="flex flex-wrap items-center gap-2">
          <code className="break-all rounded bg-surface-container px-1 text-on-surface">{row.cli}</code>
          <CopyButton text={row.cli} />
        </div>
      )}
    </div>
  )
}

function Field({ row, value, invalid, onChange }: { row: Row; value: string; invalid: boolean; onChange: (v: string) => void }): JSX.Element {
  const options = row.kind === 'bool' ? ['true', 'false'] : row.choices
  if (options !== null && (row.kind === 'bool' || row.kind === 'choice')) {
    return (
      <select aria-label={row.key} className={FIELD} value={value} onChange={(e) => onChange(e.target.value)}>
        {options.map((o) => (
          <option key={o} value={o}>
            {o}
          </option>
        ))}
      </select>
    )
  }
  const whole = row.kind === INT
  const numeric = whole || row.kind === 'float'
  return (
    <input
      aria-label={row.key}
      aria-invalid={invalid}
      type={numeric ? 'number' : 'text'}
      step={whole ? 1 : 'any'}
      className={FIELD}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  )
}

export interface EditProps {
  edit: Edit | null
  locked: boolean
  saving: boolean
  onEdit: (e: Edit | null) => void
  onSave: (row: Row, value: unknown) => void
}

function Editor({ row, edit, saving, onEdit, onSave }: EditProps & { row: Row; edit: Edit }): JSX.Element {
  const value = parseValue(row.kind, edit.value)
  const invalid = value === undefined
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Field row={row} value={edit.value} invalid={invalid} onChange={(v) => onEdit({ ...edit, value: v })} />
      <button type="button" className={TONAL} disabled={invalid || saving} onClick={() => onSave(row, value)}>
        Save
      </button>
      <button type="button" className={TEXT_BUTTON} onClick={() => onEdit(null)}>
        Cancel
      </button>
      {invalid && <p className="w-full text-xs text-error-mark">{`Enter a ${row.kind === INT ? 'whole number' : 'number'}`}</p>}
    </div>
  )
}

// Edit opens this row's editor in place of the open one; a changed value there is lost, so it
// asks first, as a tab switch does.
function EditButton({ row, locked, onEdit }: EditProps & { row: Row }): JSX.Element {
  const text = editText(row)
  const open = () => {
    if (confirmTabSwitch()) onEdit({ id: rowId(row), initial: text, value: text })
  }
  return (
    <button type="button" aria-label={`Edit ${row.key}`} className={TONAL} disabled={locked} onClick={open}>
      Edit
    </button>
  )
}

// One setting is one row group: the values on the first line, and on a full-width line under it
// the editor or why the UI does not edit the row, so a long command never widens the table.
export function SettingsRow(props: EditProps & { row: Row }): JSX.Element {
  const { row, edit } = props
  const editing = edit !== null && edit.id === rowId(row)
  return (
    <tbody className="border-t border-outline-variant">
      <tr className="align-top">
        <th scope="row" className="break-all py-2 pr-3 text-left font-medium">
          {row.key}
        </th>
        <td className={`break-all py-2 pr-3 ${row.active === null ? 'text-on-surface-variant' : ''}`}>{formatValue(row.active)}</td>
        <td className="py-2 pr-3">
          <Proposed row={row} />
        </td>
        <td className="py-2 text-right">{row.editable && !editing && <EditButton {...props} />}</td>
      </tr>
      {(!row.editable || editing) && (
        <tr>
          <td colSpan={4} className="pb-2">
            {editing ? <Editor {...props} edit={edit} /> : <ReadOnly row={row} />}
          </td>
        </tr>
      )}
    </tbody>
  )
}
