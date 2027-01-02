import { CircleExclamationPoint } from 'lucide-react'
import type { JSX } from 'react'
import type { Finding, Unchecked } from '@/lib/api'
import { CopyCommand } from '../CopyCommand'
import { IssueLink } from '../IssueLink'
import { Panel } from '../Panel'

function Row({ finding }: { finding: Finding }): JSX.Element {
  return (
    // wrap-anywhere: an unbroken reason wraps instead of widening the stack past a narrow screen (UI-28).
    <li className="space-y-1 wrap-anywhere">
      <p>
        <IssueLink repo={finding.repo} issue={finding.issue} /> <span className="font-medium">{finding.rule}</span>
      </p>
      <p className="whitespace-pre-wrap">{finding.reason}</p>
      {finding.fix !== '' && <CopyCommand text={finding.fix} />}
    </li>
  )
}

// The Contradictions stack: the issues a rule of the controller flags as contradicting themselves, each
// with the command that repairs it. There is no empty state: the caller leaves the stack out without
// findings, and out while the read failed.
export function Contradictions({ items, loading }: { items: Finding[]; loading: boolean }): JSX.Element {
  return (
    <Panel id="contradictions" title="Contradictions" icon={CircleExclamationPoint} count={items.length} error={null} loading={loading}>
      <ul className="space-y-4">
        {items.map((f) => (
          <Row key={`${f.repo}#${f.issue}#${f.rule}`} finding={f} />
        ))}
      </ul>
    </Panel>
  )
}

// One line per rule that could not check a repo, outside any stack: unknown is not a finding.
export function UncheckedNotices({ items }: { items: Unchecked[] }): JSX.Element | null {
  if (items.length === 0) return null
  return (
    <div className="space-y-1 text-sm wrap-anywhere">
      {items.map((u) => (
        <p key={`${u.repo}#${u.rule}`} role="status" className="flex items-start gap-2 text-on-surface-variant">
          <CircleExclamationPoint aria-hidden className="mt-0.5 size-4 flex-none" />
          <span>
            {u.repo}: niet gecontroleerd: {u.rule} — {u.reason}
          </span>
        </p>
      ))}
    </div>
  )
}
