import type { CSSProperties, JSX } from 'react'
import { HUMAN_TURN_CLASS } from '@/components/linkClass'
import type { IssueStateName } from '@/lib/priorities/derive'
import { DIMMED_CLASS } from './dimmed'

export type BlockState = IssueStateName

interface BlockProps {
  state: BlockState
  // A blockade lies on the issue: the cross over the shape.
  blocked?: boolean
  // Milestone colour: fill of a done block, stripe colour of an active one.
  color: string
  title: string
  href?: string
  // Number shown inside the block; undefined when it does not fit.
  label?: number | string
  // Outside blockers: solid border in the colour of their own milestone.
  borderColor?: string
  // Set where the block itself is the issue (the milestone bar); a card dims as a whole instead.
  dimmed?: boolean
  testId?: string
  className?: string
}

// The dashed line of needs_session is an outline, so a solid borderColor (outside blockers) cannot
// replace it. It is a class, not an inline style, so the focus ring replaces it on focus (UI-26).
const DASHED_OUTLINE =
  'outline-[1.5px] outline-dashed outline-foreground outline-offset-[-1.5px] focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-focus-ring focus-visible:outline-offset-2'

const SHAPE: Record<BlockState, { className: string; style: (color: string) => CSSProperties }> = {
  done: { className: '', style: (c) => ({ background: c }) },
  active: { className: 'stripe', style: (c) => ({ ['--ms-color' as string]: c }) },
  ready: { className: 'bg-surface-container-high', style: () => ({}) },
  needs_session: { className: `bg-surface ${DASHED_OUTLINE}`, style: () => ({}) },
  needs_action: { className: 'bg-surface', style: () => ({ boxShadow: 'inset 0 0 0 2px var(--foreground)' }) },
}

// A vector cross corner to corner: it stretches with the block and keeps its stroke width.
export function Cross(): JSX.Element {
  return (
    <svg
      aria-hidden
      viewBox="0 0 10 10"
      preserveAspectRatio="none"
      className="pointer-events-none absolute inset-0 size-full"
      style={{ stroke: 'var(--on-surface-variant)' }}
    >
      <line x1="0" y1="0" x2="10" y2="10" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
      <line x1="10" y1="0" x2="0" y2="10" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
    </svg>
  )
}

// One block of the shape language, shared by the milestone bar, the outside column and the legend.
export function Block({
  state,
  blocked = false,
  color,
  title,
  href,
  label,
  borderColor,
  dimmed,
  testId = 'block',
  className = '',
}: BlockProps): JSX.Element {
  const shape = SHAPE[state]
  const style: CSSProperties = {
    ...shape.style(color),
    ...(borderColor ? { border: `1.5px solid ${borderColor}` } : {}),
  }
  const cls = `${blocked ? 'relative ' : ''}flex items-center justify-center overflow-hidden rounded-sm text-2xs font-bold ${shape.className} ${className}${dimmed ? ` ${DIMMED_CLASS}` : ''}`
  const underlined = state === 'needs_session' || state === 'needs_action'
  const chip =
    label === undefined ? null : (
      <span
        data-underlined={underlined ? 'true' : undefined}
        className={`relative rounded-sm bg-surface-raised px-0.5 text-on-surface${underlined ? ` ${HUMAN_TURN_CLASS}` : ''}`}
      >
        {label}
      </span>
    )
  const inner = (
    <>
      {blocked && <Cross />}
      {chip}
    </>
  )
  const common = {
    'data-testid': testId,
    'data-state': state,
    'data-dimmed': dimmed,
    title,
    className: cls,
    style,
  }
  return href ? (
    <a {...common} href={href} target="_blank" rel="noreferrer">
      {inner}
    </a>
  ) : (
    <i {...common}>{inner}</i>
  )
}
