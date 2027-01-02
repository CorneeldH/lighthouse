import { Trash2 } from 'lucide-react'
import type { JSX } from 'react'
import { ApiError, RELOAD, SERVER_DOWN } from '@/lib/api'
import { useCleanup, useRuns } from '@/lib/queries'
import { EmptyState } from './EmptyState'
import { RunSubject } from './RunSubject'
import { Panel } from './Panel'
import { WorkspaceLink } from './WorkspaceLink'

function cleanupErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    return `Leftover workspaces unavailable: ${err.detail === '' ? `HTTP ${err.status}` : err.detail}${RELOAD}`
  }
  return SERVER_DOWN
}

export function CleanupList(): JSX.Element {
  const { data, error, isPending } = useCleanup()
  // The forge url rides along with /api/runs; without it the id stays plain text.
  const { data: runs } = useRuns()
  return (
    <Panel
      id="cleanup"
      title="Leftover workspaces"
      icon={Trash2}
      count={data?.length}
      error={error}
      errorText={cleanupErrorText}
      loading={isPending && !error}
    >
      {data && data.length === 0 && <EmptyState what="No leftover workspaces" next="A finished run that leaves its workspace behind appears here." />}
      {data && data.length > 0 && (
        <ul className="space-y-4">
          {data.map((l) => (
            <li key={`${l.repo}/${l.workspace_id}`} className="space-y-1">
              <p>
                <RunSubject repo={l.repo} issue={l.issue} schedule={l.schedule} />{' '}
                <WorkspaceLink id={l.workspace_id} forgeUrl={runs?.workspaceUrl ?? ''} />
              </p>
              <p>
                <code>{l.path}</code>
              </p>
              <p>{l.reason}</p>
              {l.recovery && (
                <p>
                  Recover: <code>{l.recovery}</code>
                </p>
              )}
            </li>
          ))}
        </ul>
      )}
    </Panel>
  )
}
