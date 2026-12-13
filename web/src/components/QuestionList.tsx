import { MessageCircleQuestion } from 'lucide-react'
import type { JSX } from 'react'
import { useQuestions } from '@/lib/queries'
import { ExternalLink } from './ExternalLink'
import { EmptyState } from './EmptyState'
import { IssueLink } from './IssueLink'
import { Panel } from './Panel'
import { roleClass } from './role'

export function QuestionList(): JSX.Element {
  const { data, error, isPending } = useQuestions()
  return (
    <Panel id="questions" title="Open questions" icon={MessageCircleQuestion} count={data?.length}
      error={error} loading={isPending && !error}
    >
      {data && data.length === 0 && <EmptyState what="No open questions" next="An agent that needs a decision asks on its issue; the question appears here with an Answer link." />}
      {data && data.length > 0 && (
        <ul className="space-y-4">
          {data.map((q) => (
            <li key={`${q.repo}#${q.number}`} className="space-y-1">
              <p>
                <IssueLink repo={q.repo} issue={q.number} />{' '}
                <IssueLink repo={q.repo} issue={q.number}>
                  {q.title}
                </IssueLink>
              </p>
              <p>
                <span className={`rounded-full px-2 py-0.5 text-xs font-medium uppercase tracking-wide ${roleClass('act')}`}>
                  {q.need}
                </span>
              </p>
              <p className="whitespace-pre-wrap">{q.question}</p>
              <ExternalLink href={q.answer_url}>Answer</ExternalLink>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  )
}
