import { Compass } from 'lucide-react'
import type { JSX, ReactNode } from 'react'
import type { Area, Direction, Item, Strategy } from '@/api/lighthouse'
import { EmptyState } from '@/components/EmptyState'
import { ExternalLink } from '@/components/ExternalLink'
import { Panel } from '@/components/Panel'
import { roleClass } from '@/components/role'
import { ApiError, forgeErrorText } from '@/lib/api'
import { useDirection } from '@/lib/queries'
import { plainText } from './plainText'
import { pointText, shortName } from './shortName'

const SUMMARY = 'min-h-6 cursor-pointer pointer-coarse:min-h-11'

// The link to a line of a document; null where the forge cannot show the text that was read.
// eslint-disable-next-line react-refresh/only-export-components -- one rule for every block, tested on its own
export function anchor(url: string, line: number): string | null {
  if (url === '') return null
  return line === 0 ? url : `${url}#L${line}`
}

// A direction that does not read is no forge failure: the cause is a file in the checkout.
function errorText(err: unknown): string {
  if (!(err instanceof ApiError)) return forgeErrorText(err)
  return `Cannot read the direction: ${err.detail === '' ? `HTTP ${err.status}` : err.detail} — fix the checkout, then reload the page`
}

const fileName = (path: string): string => path.slice(path.lastIndexOf('/') + 1)

// Hard wraps of the document are no line breaks; list items and paragraphs keep theirs.
const unwrap = (text: string): string => plainText(text).replace(/(?<!\n)\n(?!\n|\s*(?:[-*]|\d+\.)\s)\s*/g, ' ')

const firstSentence = (text: string): string => {
  const plain = plainText(text).replace(/\s+/g, ' ').trim()
  const end = plain.search(/[.!?](?= |$)/)
  return end < 0 ? plain : plain.slice(0, end + 1)
}

function BlockLink({ url, line, label }: { url: string; line: number; label: string }): JSX.Element | null {
  const href = anchor(url, line)
  if (href === null) return null
  return (
    <ExternalLink href={href} label={`Source of ${label}`}>
      source
    </ExternalLink>
  )
}

// Where the text was read: the strategy, the commit, and what differs from the agreed version.
function SourceLine({ direction }: { direction: Direction }): JSX.Element {
  const { strategy, commit, branch, default_branch, dirty, on_origin } = direction
  const notes = [
    commit.slice(0, 7),
    branch === default_branch ? '' : branch,
    dirty ? 'locally modified' : '',
    on_origin || commit === '' ? '' : 'not on origin',
  ].filter((n) => n !== '')
  let file: ReactNode = null
  if (strategy) file = strategy.url === '' ? strategy.path : <ExternalLink href={strategy.url}>{fileName(strategy.path)}</ExternalLink>
  return (
    <p data-testid="course-source" className="text-sm wrap-anywhere text-on-surface-variant">
      {file}
      {notes.map((note, i) => (
        <span key={note}>
          {i > 0 || file !== null ? ' · ' : ''}
          {note}
        </span>
      ))}
    </p>
  )
}

function Row({ title, children }: { title: string; children: ReactNode }): JSX.Element {
  return (
    <>
      <dt className="font-medium">{title}</dt>
      <dd className="min-w-0 space-y-1">{children}</dd>
    </>
  )
}

function Items({ items }: { items: Item[] }): JSX.Element {
  return (
    <ul className="space-y-1">
      {items.map((it) => (
        <li key={it.line} className="wrap-anywhere">
          {it.id !== '' && <span className="font-medium">{it.id}</span>}
          {it.id !== '' && ' '}
          {pointText(it.text)}
        </li>
      ))}
    </ul>
  )
}

function StrategyRows({ strategy }: { strategy: Strategy & object }): JSX.Element {
  const { url, diagnosis } = strategy
  const audience = strategy.audience ?? []
  const policy = strategy.policy ?? []
  const notNow = strategy.not_now ?? []
  const missing = <p className="text-on-surface-variant">Not filled in in {fileName(strategy.path)}.</p>
  const summary = plainText(diagnosis.text).replace(/\s+/g, ' ')
  return (
    <>
      <Row title="Diagnosis">
        {diagnosis.text === '' ? (
          missing
        ) : (
          <details>
            <summary className={`truncate ${SUMMARY}`} title={summary}>
              {summary}
            </summary>
            <p className="py-1 wrap-anywhere whitespace-pre-line">{unwrap(diagnosis.text)}</p>
            <BlockLink url={url} line={diagnosis.line} label="Diagnosis" />
          </details>
        )}
      </Row>
      <Row title="Audience">
        {audience.length === 0 ? (
          missing
        ) : (
          <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1">
            <ol data-testid="course-audience" className="flex flex-wrap gap-x-4 gap-y-1">
              {audience.map((it, i) => (
                <li key={it.line} title={pointText(it.text)} className="wrap-anywhere">
                  <span className="text-on-surface-variant tabular-nums">{i + 1}</span> {shortName(it.text)}
                </li>
              ))}
            </ol>
            <BlockLink url={url} line={audience[0]!.line} label="Audience" />
          </div>
        )}
      </Row>
      <Row title="Policy">
        {policy.length === 0 ? (
          missing
        ) : (
          <details>
            <summary className={SUMMARY}>{`${policy.length} ${policy.length === 1 ? 'point' : 'points'}`}</summary>
            <Items items={policy} />
            <BlockLink url={url} line={policy[0]!.line} label="Policy" />
          </details>
        )}
      </Row>
      <Row title="Not now">
        {notNow.length === 0 ? (
          missing
        ) : (
          <details>
            <summary className={`wrap-anywhere ${SUMMARY}`}>{notNow.map((it) => `${it.id} ${shortName(it.text)}`.trim()).join(' · ')}</summary>
            <Items items={notNow} />
            <BlockLink url={url} line={notNow[0]!.line} label="Not now" />
          </details>
        )}
      </Row>
    </>
  )
}

function AreaDetails({ area }: { area: Area }): JSX.Element {
  const policy = area.policy ?? []
  const notNow = area.not_now ?? []
  return (
    <details className="min-w-0 open:w-full">
      <summary className={`wrap-anywhere ${SUMMARY}`}>{area.name}</summary>
      <div className="space-y-2 border-l border-outline-variant py-1 pl-3">
        <p className="wrap-anywhere">{area.crux.text === '' ? 'No crux filled in.' : firstSentence(area.crux.text)}</p>
        {policy.length > 0 && (
          <>
            <p className="font-medium">Policy</p>
            <Items items={policy} />
          </>
        )}
        {notNow.length > 0 && (
          <>
            <p className="font-medium">Not now</p>
            <Items items={notNow} />
          </>
        )}
        {area.url === '' ? (
          <p className="text-sm wrap-anywhere text-on-surface-variant">{area.path}</p>
        ) : (
          <BlockLink url={area.url} line={area.crux.line} label={`area ${area.name}`} />
        )}
      </div>
    </details>
  )
}

function Findings({ count }: { count: number }): JSX.Element {
  return (
    <p className="text-sm">
      <span className={`rounded-full ${roleClass('wait')} px-2 py-0.5 font-medium`}>{`⚠ ${count} ${count === 1 ? 'finding' : 'findings'}`}</span> Run{' '}
      <code>lighthouse direction check</code> to list them.
    </p>
  )
}

function Content({ direction }: { direction: Direction }): JSX.Element {
  if (!direction.configured) {
    return <EmptyState what="This repo has no direction documents." next="Turn them on with `lighthouse init --direction` in the repo." />
  }
  const areas = direction.areas ?? []
  const findings = direction.findings?.length ?? 0
  return (
    <>
      <SourceLine direction={direction} />
      {direction.strategy === null && (
        <EmptyState what="The strategy is missing." next="Write it and set [paths] strategy in lighthouse.toml to its path." />
      )}
      <dl className="grid gap-x-4 gap-y-3 sm:grid-cols-[7rem_minmax(0,1fr)]">
        {direction.strategy && <StrategyRows strategy={direction.strategy} />}
        <Row title="Areas">
          {areas.length === 0 ? (
            <p className="text-on-surface-variant">No areas yet: add one file per area to the [paths] areas directory.</p>
          ) : (
            <div className="flex flex-wrap items-start gap-x-4 gap-y-1">
              {areas.map((a) => (
                <AreaDetails key={a.name} area={a} />
              ))}
            </div>
          )}
        </Row>
      </dl>
      {findings > 0 && <Findings count={findings} />}
    </>
  )
}

// What to do about an unavailable direction: another repo's checkout asks for another step than none.
function nextStep(reason: string): string {
  if (reason.startsWith('checkout at ')) return 'Run `lighthouse serve` in a checkout of this repo, or correct `--repo`, then reload the page.'
  return 'Add a checkout of this repo to [dispatch] repos in host.toml, then reload the page.'
}

// The direction of one repo: its strategy and areas, read from the checkout serve runs next to.
export function Course({ repo }: { repo: string }): JSX.Element {
  const { data, error, isPending } = useDirection(repo)
  return (
    <Panel id="course" title="Course" icon={Compass} error={error} errorText={errorText} loading={isPending && !error}>
      {data && !data.available && (
        <EmptyState what={`No direction: ${data.reason}.`} next={nextStep(data.reason)} />
      )}
      {data?.available && data.direction && <Content direction={data.direction} />}
    </Panel>
  )
}
