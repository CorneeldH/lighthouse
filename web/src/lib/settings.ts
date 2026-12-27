import type { Row, Settings } from '@/api/lighthouse'

// The pure parts of the settings panel and the bar on every tab: how a value reads, how the
// text of the editor becomes a value, and how many changes wait for a PR.

const NOT_SET = 'not set'

// The edit in progress: one row at a time, its text as the reader typed it.
export interface Edit {
  id: string
  initial: string
  value: string
}

export function rowId(row: Row): string {
  return `${row.layer}:${row.key}`
}

// A value as the panel shows it: text bare, anything else as JSON.
export function formatValue(v: unknown): string {
  if (v === null || v === undefined) return NOT_SET
  return typeof v === 'string' ? v : JSON.stringify(v)
}

// The text the editor starts from: the proposal when there is one, else the active value.
export function editText(row: Row): string {
  const v = row.state === 'active' ? row.active : row.proposed
  if (v === null || v === undefined) return ''
  return typeof v === 'string' ? v : JSON.stringify(v)
}

// The value to send for the text of the editor, or undefined when the text is not of the kind.
export function parseValue(kind: string, text: string): unknown {
  if (kind === 'bool') return text === 'true'
  if (kind !== 'int' && kind !== 'float') return text
  const n = Number(text)
  if (text.trim() === '' || !Number.isFinite(n) || (kind === 'int' && !Number.isInteger(n))) return undefined
  return n
}

export function changesText(n: number): string {
  return n === 1 ? '1 change not in a PR' : `${n} changes not in a PR`
}

export function localChanges(s: Settings): number {
  return (s.rows ?? []).filter((r) => r.state === 'local').length
}
