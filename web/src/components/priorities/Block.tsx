import type { CSSProperties, JSX } from 'react'
import { HUMAN_TURN_CLASS } from '@/components/linkClass'
import type { IssueStateName } from '@/lib/priorities/derive'
import { showsCross } from '@/lib/priorities/highlight'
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
  // Merged after the style of the shape: the width a view gives the block.
  style?: CSSProperties
}

// The fill tells the state. needs_session is a light shape with a thin line; a solid borderColor
// (outside blockers) takes the place of that line. needs_action keeps the plain surface: its number
// sits in a pill in the milestone colour, or a dot when there is no number.
const THIN_LINE = 'inset 0 0 0 1px var(--outline)'

const SHAPE: Record<BlockState, { className: string; style: (color: string) => CSSProperties }> = {
  done: { className: '', style: (c) => ({ background: c }) },
  active: { className: 'stripe', style: (c) => ({ ['--ms-color' as string]: c }) },
  ready: { className: 'bg-surface-container-high', style: () => ({}) },
  needs_session: { className: 'bg-human-surface', style: () => ({ boxShadow: THIN_LINE }) },
  needs_action: { className: 'bg-surface', style: () => ({}) },
}

// The chip that carries the number, per state.
const CHIP: Record<BlockState, string> = {
  done: 'rounded-sm bg-surface-raised px-0.5 text-on-surface',
  active: 'rounded-sm bg-surface-raised px-0.5 text-on-surface',
  ready: 'rounded-sm bg-surface-raised px-0.5 text-on-surface',
  needs_session: 'rounded-sm bg-human-surface px-0.5 text-xs font-extrabold text-on-human-surface',
  needs_action: 'human-pill rounded-full px-1 text-2xs font-bold',
}

// A vector cross corner to corner: it stretches with the block and keeps its stroke width.
// On the light surface of needs_session (onHuman) the cross keeps its light value in both themes.
export function Cross({ onHuman = false }: { onHuman?: boolean }): JSX.Element {
  return (
    <svg
      aria-hidden
      viewBox="0 0 10 10"
      preserveAspectRatio="none"
      className={`pointer-events-none absolute inset-0 size-full${onHuman ? ' scheme-light' : ''}`}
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
  style: extra,
}: BlockProps): JSX.Element {
  const shape = SHAPE[state]
  const style: CSSProperties = {
    ...shape.style(color),
    ...(borderColor ? { border: `1.5px solid ${borderColor}`, boxShadow: undefined } : {}),
    ...extra,
  }
  const cross = showsCross({ state, blocked })
  const pill = state === 'needs_action' ? { ['--ms-color' as string]: color } : undefined
  const cls = `${cross ? 'relative ' : ''}flex items-center justify-center overflow-hidden rounded-sm text-2xs font-bold ${shape.className} ${className}${dimmed ? ` ${DIMMED_CLASS}` : ''}`
  const underlined = state === 'needs_session' || state === 'needs_action'
  const chip =
    label === undefined ? null : (
      <span
        data-underlined={underlined ? 'true' : undefined}
        className={`relative ${CHIP[state]}${underlined ? ` ${HUMAN_TURN_CLASS}` : ''}`}
        style={pill}
      >
        {label}
      </span>
    )
  const inner = (
    <>
      {cross && <Cross onHuman={state === 'needs_session'} />}
      {chip ??
        (state === 'needs_action' && (
          <span data-testid="human-dot" aria-hidden className="human-pill size-[7px] rounded-full" style={pill} />
        ))}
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
