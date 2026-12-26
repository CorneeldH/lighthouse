import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import type { IssueStateName } from '@/lib/priorities/derive'
import { Block } from './Block'

afterEach(cleanup)

const STATES: IssueStateName[] = ['done', 'active', 'ready', 'needs_session', 'needs_action']

const block = () => screen.getByTestId('block')

describe('Block chip', () => {
  it.each(['done', 'active', 'ready'] as IssueStateName[])('shows the bare number on a light chip (%s)', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" label={1234} />)
    const chip = screen.getByText('1234')
    expect(chip.textContent).toBe('1234')
    expect(chip.className).toContain('bg-surface-raised')
    expect(chip.className).toContain('text-on-surface')
    expect(chip.className).not.toContain('bg-background/70')
  })

  it('sets the number of needs_session in extra bold', () => {
    render(<Block state="needs_session" color="#2f5bd8" title="t" label={1234} />)
    const chip = screen.getByText('1234').className.split(' ')
    for (const c of ['font-extrabold', 'text-xs', 'bg-human-surface', 'text-on-human-surface']) expect(chip).toContain(c)
  })

  it('sets the number of needs_action in a pill in the milestone colour', () => {
    render(<Block state="needs_action" color="#2f5bd8" title="t" label={1234} />)
    const chip = screen.getByText('1234')
    expect(chip.className.split(' ')).toContain('human-pill')
    expect(chip.className.split(' ')).toContain('rounded-full')
    expect(chip.style.getPropertyValue('--ms-color')).toBe('#2f5bd8')
  })

  it('shows a dot for needs_action without a number', () => {
    render(<Block state="needs_action" color="#2f5bd8" title="t" />)
    expect(screen.getByTestId('human-dot').className.split(' ')).toContain('human-pill')
    cleanup()
    render(<Block state="needs_action" color="#2f5bd8" title="t" label={7} />)
    expect(screen.queryByTestId('human-dot')).toBeNull()
  })

  it.each(['done', 'active', 'ready', 'needs_session'] as IssueStateName[])('shows no dot in any other state (%s)', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" />)
    expect(screen.queryByTestId('human-dot')).toBeNull()
  })
})

describe('Block controller border', () => {
  const bordered = () => block().className.split(' ').includes('border-on-surface')
  it.each(['ready', 'active'] as IssueStateName[])('draws the 2px on-surface border on %s', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" controller />)
    expect(bordered()).toBe(true)
    expect(block().className.split(' ')).toContain('border-2')
  })
  it.each(['needs_session', 'needs_action', 'done'] as IssueStateName[])('draws none on %s', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" controller />)
    expect(bordered()).toBe(false)
  })
  it('draws none without controller, and none on an outside block', () => {
    render(<Block state="ready" color="#2f5bd8" title="t" />)
    expect(bordered()).toBe(false)
    cleanup()
    render(<Block state="ready" color="#2f5bd8" title="t" controller borderColor="#123456" />)
    expect(bordered()).toBe(false)
  })
})

describe('Block shapes', () => {
  it.each(STATES)('sets data-state and no data-needs-human (%s)', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" label={7} />)
    expect(block().getAttribute('data-state')).toBe(state)
    expect(block().hasAttribute('data-needs-human')).toBe(false)
  })

  it.each(STATES)('never underlines the number: the fill tells the state (%s)', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" label={7} />)
    const num = screen.getByText('7')
    expect(num.className).not.toContain('underline')
    expect(num.className).not.toContain('decoration-act-mark')
  })

  it.each(['needs_session', 'needs_action'] as IssueStateName[])('draws %s as a white shape with a thin line', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" />)
    expect(block().className.split(' ')).toContain('bg-human-surface')
    expect(block().style.boxShadow).toBe('inset 0 0 0 1px var(--outline)')
    expect(block().className).not.toContain('outline-dashed')
  })

  it.each(['needs_session', 'needs_action'] as IssueStateName[])('leaves out the thin line of %s next to a border in a milestone colour', (state) => {
    render(<Block state={state} color="#2f5bd8" title="t" borderColor="rgb(18, 52, 86)" />)
    expect(block().style.boxShadow).toBe('')
    expect(block().style.border).toBe('1.5px solid rgb(18, 52, 86)')
  })

  it('draws active as stripes in the milestone colour', () => {
    render(<Block state="active" color="#2f5bd8" title="t" />)
    expect(block().className).toContain('stripe')
    expect(block().style.getPropertyValue('--ms-color')).toBe('#2f5bd8')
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

  it.each([
    ['ready', 1],
    ['active', 1],
    ['needs_session', 1],
    ['needs_action', 0],
  ] as [IssueStateName, number][])('draws the cross on ready, active and needs_session, never on needs_action (%s)', (state, n) => {
    render(<Block state={state} blocked color="#2f5bd8" title="t" label={7} />)
    expect(block().querySelectorAll('svg')).toHaveLength(n)
  })

  it('keeps the cross dark on the light surface of needs_session', () => {
    render(<Block state="needs_session" blocked color="#2f5bd8" title="t" />)
    expect(block().querySelector('svg')!.getAttribute('class')).toContain('scheme-light')
    cleanup()
    render(<Block state="ready" blocked color="#2f5bd8" title="t" />)
    expect(block().querySelector('svg')!.getAttribute('class')).not.toContain('scheme-light')
  })

  it('accepts a style that wins over the style of the shape', () => {
    render(<Block state="done" color="#2f5bd8" title="t" style={{ minWidth: 40, background: 'red' }} />)
    expect(block().style.minWidth).toBe('40px')
    expect(block().style.background).toBe('red')
  })
})
