import type { CSSProperties, JSX } from 'react'
import type { IssueStateName } from '@/lib/priorities/derive'
import { showsControllerBorder, showsCross } from '@/lib/priorities/highlight'
import { DIMMED_CLASS } from './dimmed'

export type BlockState = IssueStateName

interface BlockProps {
  state: BlockState
  // A blockade lies on the issue: the cross over the shape.
  blocked?: boolean
  // The issue lies with the controller: a 2px border, on to do and active blocks only.
  controller?: boolean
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

// The fill tells the state. A person is at turn on needs_session and needs_action: a white shape
// with a thin line, which a solid borderColor (outside blockers) replaces. needs_session sets its
// number in extra bold; needs_action sets it in a pill in the milestone colour, or shows a dot
// when there is no number.
const THIN_LINE = 'inset 0 0 0 1px var(--outline)'
const PLAIN_CHIP = 'rounded-sm bg-surface-raised px-0.5 text-on-surface'

interface Shape {
  className: string
  style: (color: string) => CSSProperties
  // Classes of the chip that carries the number.
  chip: string
  // A person is at turn: the shape is light in both themes.
  human?: boolean
  // The number sits in a pill in the milestone colour; without a number a dot takes its place.
  pill?: boolean
}

const SHAPE: Record<BlockState, Shape> = {
  done: { className: '', style: (c) => ({ background: c }), chip: PLAIN_CHIP },
  active: { className: 'stripe', style: (c) => ({ ['--ms-color' as string]: c }), chip: PLAIN_CHIP },
  ready: { className: 'bg-surface-container-high', style: () => ({}), chip: PLAIN_CHIP },
  needs_session: {
    className: 'bg-human-surface',
    style: () => ({ boxShadow: THIN_LINE }),
    chip: 'rounded-sm bg-human-surface px-0.5 text-xs font-extrabold text-on-human-surface',
    human: true,
  },
  needs_action: {
    className: 'bg-human-surface',
    style: () => ({ boxShadow: THIN_LINE }),
    chip: 'human-pill rounded-full px-1 text-2xs font-bold',
    human: true,
    pill: true,
  },
}

// A vector cross corner to corner: it stretches with the block and keeps its stroke width.
// On the light surface of a block where a person is at turn (onHuman) the cross keeps its light
// value in both themes.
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
  controller = false,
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
  const pill = shape.pill ? { ['--ms-color' as string]: color } : undefined
  // An outside block (borderColor) keeps its own border. border-box keeps the number where it was.
  const ring = controller && !borderColor && showsControllerBorder({ state, controller }) ? 'box-border border-2 border-on-surface ' : ''
  const cls = `${ring}${cross ? 'relative ' : ''}flex items-center justify-center overflow-hidden rounded-sm text-2xs font-bold ${shape.className} ${className}${dimmed ? ` ${DIMMED_CLASS}` : ''}`
  const chip =
    label === undefined ? null : (
      <span className={`relative ${shape.chip}`} style={pill}>
        {label}
      </span>
    )
  const inner = (
    <>
      {cross && <Cross onHuman={shape.human === true} />}
      {chip ??
        (pill && (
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
