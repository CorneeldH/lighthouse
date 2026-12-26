import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { IssueStateName } from '@/lib/priorities/derive'
import { Block } from './Block'

afterEach(cleanup)

const STATES: IssueStateName[] = ['done', 'active', 'ready', 'needs_session', 'needs_action']
const UNDERLINED: IssueStateName[] = ['needs_session', 'needs_action']

const block = () => screen.getByTestId('block')

describe('Block chip', () => {
  it.each(STATES)('shows the bare number on a light chip (%s)', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" label={1234} />)
    const chip = screen.getByText('1234')
    expect(chip.textContent).toBe('1234')
    expect(chip.className).toContain('bg-surface-raised')
    expect(chip.className).toContain('text-on-surface')
    expect(chip.className).not.toContain('bg-background/70')
  })
})

describe('Block shapes', () => {
  it.each(STATES)('sets data-state and no data-needs-human (%s)', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" label={7} />)
    expect(block().getAttribute('data-state')).toBe(state)
    expect(block().hasAttribute('data-needs-human')).toBe(false)
  })

  it.each(STATES)('underlines the number only for needs_session and needs_action (%s)', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" label={7} />)
    const num = screen.getByText('7')
    if (UNDERLINED.includes(state)) {
      expect(num.getAttribute('data-underlined')).toBe('true')
      expect(num.className).toContain('underline underline-offset-2 decoration-2')
      expect(num.className).toContain('decoration-act-mark')
    } else {
      expect(num.hasAttribute('data-underlined')).toBe(false)
      expect(num.className).not.toContain('underline')
    }
  })

  it('draws needs_session with a 1.5px dashed foreground outline, kept next to a solid border', () => {
    render(<Block state="needs_session" color="#2f5bd8" title="t" borderColor="rgb(18, 52, 86)" />)
    expect(block().className).toContain('outline-[1.5px] outline-dashed outline-foreground outline-offset-[-1.5px]')
    // The focus ring replaces the dashed line on focus (UI-26).
    expect(block().className).toContain('focus-visible:outline-solid focus-visible:outline-focus-ring')
    expect(block().style.border).toBe('1.5px solid rgb(18, 52, 86)')
  })

  it('draws active as stripes in the milestone colour', () => {
    render(<Block state="active" color="#2f5bd8" title="t" />)
    expect(block().className).toContain('stripe')
    expect(block().style.getPropertyValue('--ms-color')).toBe('#2f5bd8')
  })

  it('draws needs_action as an empty shape with an inset 2px foreground line, kept next to a solid border', () => {
    render(<Block state="needs_action" color="#2f5bd8" title="t" borderColor="rgb(18, 52, 86)" />)
    expect(block().className.split(' ')).toContain('bg-surface')
    // Stripes mean active: work that has started.
    expect(block().className).not.toContain('stripe')
    expect(block().style.boxShadow).toBe('inset 0 0 0 2px var(--foreground)')
    expect(block().style.border).toBe('1.5px solid rgb(18, 52, 86)')
  })

  it('draws a blockade as a vector cross that stretches with the block', () => {
    render(<Block state="ready" blocked color="#2f5bd8" title="t" label={3} />)
    const svg = block().querySelector('svg')!
    expect(svg.getAttribute('preserveAspectRatio')).toBe('none')
    const lines = svg.querySelectorAll('line')
    expect(lines).toHaveLength(2)
    lines.forEach((l) => expect(l.getAttribute('vector-effect')).toBe('non-scaling-stroke'))
  })

  it.each(['done', 'active', 'ready', 'needs_session', 'needs_action'] as IssueStateName[])(
    'draws no cross without a blockade (%s)',
    (state) => {
      render(<Block state={state} color="#2f5bd8" title="t" />)
      expect(block().querySelector('svg')).toBeNull()
    },
  )

  it.each(['ready', 'needs_session', 'active', 'needs_action', 'done'] as IssueStateName[])(
    'lays the cross over the shape of %s and keeps the number underline rule',
    (state) => {
      render(<Block state={state} blocked color="#2f5bd8" title="t" label={7} />)
      expect(block().getAttribute('data-state')).toBe(state)
      expect(block().querySelectorAll('svg')).toHaveLength(1)
      expect(screen.getByText('7').getAttribute('data-underlined') === 'true').toBe(UNDERLINED.includes(state))
    },
  )

  it('keeps the dashed outline of needs_session under the cross', () => {
    render(<Block state="needs_session" blocked color="#2f5bd8" title="t" />)
    expect(block().className).toContain('outline-dashed')
    expect(block().querySelector('svg')).not.toBeNull()
  })
})
