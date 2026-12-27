import type { LucideIcon } from 'lucide-react'
import type { JSX } from 'react'
import type { InboxItem } from '@/lib/api'
import { EmptyState } from '../EmptyState'
import { ExternalLink } from '../ExternalLink'
import { IssueLink } from '../IssueLink'
import { Panel } from '../Panel'
import { roleClass, type Role } from '../role'
import { AnswerControls } from './AnswerControls'

const TAG = 'rounded-full px-2 py-0.5 text-xs font-medium tracking-wide'

// The blocked tags of an item: one per open blocker, with the repo when it is another one, or a
// bare `blocked` when only a label blocks it (an empty blocked_by never reads as #0).
function blockedTags(item: InboxItem): string[] {
  if (!item.blocked) return []
  if (item.blocked_by.length === 0) return ['blocked']
  return item.blocked_by.map((b) => (b.repo === item.repo ? `blocked by #${b.issue}` : `blocked by ${b.repo}#${b.issue}`))
}

function Tag({ meaning, children }: { meaning: Role; children: string }): JSX.Element {
  return <span className={`${TAG} ${roleClass(meaning)}`}>{children}</span>
}

// `answer` undefined: the row gets no controls; false: they show, disabled.
function Row({ item, answer }: { item: InboxItem; answer: boolean | undefined }): JSX.Element {
  const blocked = blockedTags(item)
  return (
    // wrap-anywhere: an unbroken title wraps instead of widening the stack past a narrow screen (UI-28).
    <li className="space-y-1 wrap-anywhere">
      <p>
        <IssueLink repo={item.repo} issue={item.number} />{' '}
        <IssueLink repo={item.repo} issue={item.number}>
          {item.title}
        </IssueLink>
      </p>
      {(item.need !== '' || blocked.length > 0) && (
        <p className="flex flex-wrap gap-2">
          {item.need !== '' && <Tag meaning="act">{item.need}</Tag>}
          {blocked.map((t) => (
            <Tag key={t} meaning="wait">
              {t}
            </Tag>
          ))}
        </p>
      )}
      {item.question !== '' && <p className="whitespace-pre-wrap">{item.question}</p>}
      {item.answer_url !== '' && <ExternalLink href={item.answer_url}>answer</ExternalLink>}
      {item.returned !== '' && <p className="text-muted-foreground">returned: {item.returned}</p>}
      {answer !== undefined && <AnswerControls item={item} enabled={answer} />}
    </li>
  )
}

interface StackProps {
  id: 'needs-action' | 'needs-session'
  title: string
  icon: LucideIcon
  items: InboxItem[] | undefined
  error: unknown
  loading: boolean
  // What the empty stack says (UI-16).
  empty: { what: string; next: string }
  // A line under the list, shown only with a current list.
  note?: string
  // Whether the rows get answer controls, and whether they are on; left out, none.
  answer?: boolean
}

// One stack of the Inbox. An error wins over old data: a failed read never shows as an empty or
// stale stack, and the count is left out while there is no current list.
export function Stack({ id, title, icon, items, error, loading, empty, note, answer }: StackProps): JSX.Element {
  const hasError = error !== null && error !== undefined
  const shown = hasError ? undefined : items
  return (
    <Panel id={id} title={title} icon={icon} count={shown?.length} error={error} loading={loading}>
      {shown && shown.length === 0 && <EmptyState what={empty.what} next={empty.next} />}
      {shown && shown.length > 0 && (
        <ul className="space-y-4">
          {shown.map((item) => (
            <Row key={`${item.repo}#${item.number}`} item={item} answer={answer} />
          ))}
        </ul>
      )}
      {shown && note !== undefined && <p className="mt-4 text-sm text-on-surface-variant">{note}</p>}
    </Panel>
  )
}
