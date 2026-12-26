import { Check, CircleExclamationPoint, Info } from 'lucide-react'
import { useId, useState, type JSX } from 'react'
import type { InboxAnswerRequest, InboxConfirm, InboxRole } from '@/api/lighthouse'
import { ApiError, type InboxItem } from '@/lib/api'
import { useInboxAction } from '@/lib/queries'
import { BUTTON, TONAL } from '@/components/buttonStyles'

// The controls under an item of Needs action: buttons for the options of an open question, a
// text field when it has none, a second click for an answer that grants rights, and Gedaan.

// What an answer carries besides the question it names.
type Draft = Pick<InboxAnswerRequest, 'choice' | 'free'>

// A picked option of a multi-part answer: inked like the main action, and aria-pressed (UI-11).
const PICKED = `${BUTTON} bg-primary text-on-primary hover:opacity-90 enabled:active:opacity-80`
const TEXT_BUTTON = `${BUTTON} text-on-surface-variant hover:bg-surface-container hover:text-on-surface`
const FIELD = 'block w-full min-h-6 rounded-md border border-outline bg-surface px-2 py-1 text-sm disabled:opacity-50 pointer-coarse:min-h-11'
const ROW = 'flex flex-wrap items-center gap-2'
const SEND = 'Verstuur antwoord'

interface OptionGroupProps {
  label: string
  options: string[]
  off: boolean
  picked?: number
  onPick: (index: number) => void
}

// The options of one sub-question. `picked` set makes them toggles (aria-pressed).
function OptionGroup({ label, options, off, picked, onPick }: OptionGroupProps): JSX.Element {
  return (
    <div role="group" aria-label={label} className={ROW}>
      {options.map((o, i) => (
        // By position: two options may share a text.
        <button key={i} type="button" className={picked === i ? PICKED : TONAL} disabled={off} aria-pressed={picked === undefined ? undefined : picked === i} onClick={() => onPick(i)}>
          {o}
        </button>
      ))}
    </div>
  )
}

// A question with more sub-questions: one pick per sub-question, then one send.
function MultiChoice({ options, off, onSubmit }: { options: string[][]; off: boolean; onSubmit: (d: Draft) => void }): JSX.Element {
  const [choice, setChoice] = useState<number[]>(() => options.map(() => -1))
  const pick = (part: number, index: number) => setChoice((c) => c.map((v, p) => (p === part ? index : v)))
  const complete = choice.every((v) => v >= 0)
  return (
    <div className="space-y-2">
      {options.map((opts, part) => (
        <OptionGroup key={part} label={`Deelvraag ${part + 1}`} options={opts} off={off} picked={choice[part]} onPick={(i) => pick(part, i)} />
      ))}
      <button type="button" className={TONAL} disabled={off || !complete} onClick={() => onSubmit({ choice })}>
        {SEND}
      </button>
    </div>
  )
}

// A question without options: the answer in words.
function FreeAnswer({ off, onSubmit }: { off: boolean; onSubmit: (d: Draft) => void }): JSX.Element {
  const id = useId()
  const [text, setText] = useState('')
  return (
    <div className="space-y-2">
      <label htmlFor={id} className="block space-y-1 text-sm text-on-surface-variant">
        <span>Antwoord</span>
        <textarea id={id} className={FIELD} rows={2} value={text} disabled={off} onChange={(e) => setText(e.target.value)} />
      </label>
      <button type="button" className={TONAL} disabled={off || text.trim() === ''} onClick={() => onSubmit({ free: text })}>
        {SEND}
      </button>
    </div>
  )
}

// A question that mixes sub-questions with and without options: serve cannot post one answer for
// both kinds, so the next step is the forge (UI-16).
function ForgeOnly({ part }: { part: number }): JSX.Element {
  return (
    <p role="status" className="flex items-start gap-2 text-sm text-on-surface-variant">
      <Info aria-hidden className="mt-0.5 size-4 flex-none" />
      <span>Deelvraag {part + 1} heeft geen opties: beantwoord deze Vraag op de forge met de link answer.</span>
    </p>
  )
}

// The answer form that fits the options: a click sends a single sub-question at once.
function AnswerForm({ options, off, onSubmit }: { options: string[][]; off: boolean; onSubmit: (d: Draft) => void }): JSX.Element {
  const [only] = options
  if (only === undefined) return <FreeAnswer off={off} onSubmit={onSubmit} />
  const bare = options.findIndex((opts) => opts.length === 0)
  if (bare >= 0) return <ForgeOnly part={bare} />
  if (options.length === 1) return <OptionGroup label="Antwoord" options={only} off={off} onPick={(i) => onSubmit({ choice: [i] })} />
  return <MultiChoice options={options} off={off} onSubmit={onSubmit} />
}

interface ConfirmStepProps {
  item: InboxItem
  confirm: InboxConfirm
  off: boolean
  onConfirm: () => void
  onCancel: () => void
}

// The second click of an answer that grants rights: it names the issue, the commit and the PR.
function ConfirmStep({ item, confirm: { sha, pr }, off, onConfirm, onCancel }: ConfirmStepProps): JSX.Element {
  return (
    <div role="group" aria-label="Bevestigen" className="space-y-2 wrap-anywhere">
      <p className="text-sm">
        Dit antwoord geeft rechten op {item.repo}#{item.number}: commit <code>{sha}</code>
        {pr > 0 && ` en PR #${pr}`}. Klik op Bevestig om het te versturen.
      </p>
      <div className={ROW}>
        <button type="button" className={TONAL} disabled={off} onClick={onConfirm}>
          Bevestig
        </button>
        <button type="button" className={TEXT_BUTTON} disabled={off} onClick={onCancel}>
          Annuleer
        </button>
      </div>
    </div>
  )
}

// What went wrong with a write and the next step (UI-16): a refusal carries its own reason.
function errorText(err: unknown): string {
  if (err instanceof ApiError) {
    const reason = err.detail === '' ? `HTTP ${err.status}` : err.detail
    return `Niet verstuurd: ${reason.replace(/\.$/, '')}. Beantwoord anders op de forge met de link answer.`
  }
  return 'Niet verstuurd: server niet bereikbaar — start `lighthouse serve` opnieuw en herlaad de pagina.'
}

function ActionError({ error }: { error: unknown }): JSX.Element {
  return (
    <p role="alert" className="flex items-start gap-2 text-sm text-on-surface">
      <CircleExclamationPoint aria-hidden className="mt-0.5 size-4 flex-none text-error-mark" />
      <span>{errorText(error)}</span>
    </p>
  )
}

// Gedaan fits a needs_action without an open question, and an open `need: do` question that
// grants no rights; an answer that grants rights goes through its options and the second click.
function offersDone(item: InboxItem): boolean {
  return !(item.question_id > 0) || (item.need === 'do' && item.confirm === undefined)
}

interface AnswerControlsProps {
  item: InboxItem
  // False while the token of serve may not answer: every control is disabled.
  enabled: boolean
}

interface QuestionPartProps {
  item: InboxItem
  off: boolean
  onAnswer: (d: Draft, confirm: boolean) => void
}

// The answer to an open question. With rights at stake the first submit only arms the answer:
// the confirmation step sends it.
function QuestionPart({ item, off, onAnswer }: QuestionPartProps): JSX.Element {
  const [armed, setArmed] = useState<Draft | null>(null)
  const { confirm } = item
  if (armed !== null && confirm !== undefined) {
    return <ConfirmStep item={item} confirm={confirm} off={off} onConfirm={() => onAnswer(armed, true)} onCancel={() => setArmed(null)} />
  }
  return <AnswerForm options={item.options} off={off} onSubmit={(d) => (confirm ? setArmed(d) : onAnswer(d, false))} />
}

// What an armed or half-picked answer was given for. A refetch that brings another question, other
// options or another commit to grant rights on remounts the answer part, so no draft of the old
// question is ever sent under the new question id.
function questionKey(item: InboxItem): string {
  return JSON.stringify([item.question_id, item.options, item.confirm?.sha ?? ''])
}

export function AnswerControls({ item, enabled }: AnswerControlsProps): JSX.Element {
  const { send, pending, error } = useInboxAction()
  const off = !enabled || pending
  const target = { repo: item.repo, issue: item.number, question_id: item.question_id }
  const answer = (d: Draft, confirm: boolean) => send({ kind: 'answer', req: { ...target, ...d, ...(confirm && { confirm }) } })
  return (
    <div className="space-y-2">
      {item.question_id > 0 && <QuestionPart key={questionKey(item)} item={item} off={off} onAnswer={answer} />}
      {offersDone(item) && (
        <button type="button" className={`${TONAL} inline-flex items-center gap-1`} disabled={off} onClick={() => send({ kind: 'done', req: target })}>
          <Check aria-hidden className="size-4" />
          Gedaan
        </button>
      )}
      {error !== null && <ActionError error={error} />}
    </div>
  )
}

// The line above the stacks while answering is off (UI-16): the reason serve gives, and the way
// on. The inbox is read again by itself, so a role still being checked clears without a reload.
export function AnswerRoleNotice({ role }: { role: InboxRole | undefined }): JSX.Element | null {
  if (role?.ok === true) return null
  const reason = role?.reason || 'deze server meldt geen rol'
  return (
    <p role="status" className="flex items-start gap-2 text-sm text-on-surface-variant wrap-anywhere">
      <Info aria-hidden className="mt-0.5 size-4 flex-none" />
      <span>
        <span>Antwoorden vanuit de UI staat uit: {reason.replace(/\.$/, '')}.</span> Beantwoord een Vraag op de forge met de link answer; de pagina kijkt vanzelf opnieuw.
      </span>
    </p>
  )
}
