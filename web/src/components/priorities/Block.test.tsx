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

describe('Block signs', () => {
  const has = (id: string) => screen.queryByTestId(id) !== null
  const seen = () => ['sign-left', 'sign-right', 'sign-clock'].filter(has)

  it('draws the left half for a blocked issue', () => {
    render(<Block state="ready" blockedIssue color="#2f5bd8" title="t" label={3} />)
    expect(seen()).toEqual(['sign-left'])
  })
  it('draws the right half for a blocked external', () => {
    render(<Block state="ready" blockedExternal color="#2f5bd8" title="t" label={3} />)
    expect(seen()).toEqual(['sign-right'])
  })
  it('draws both halves', () => {
    render(<Block state="ready" blockedIssue blockedExternal color="#2f5bd8" title="t" label={3} />)
    expect(seen()).toEqual(['sign-left', 'sign-right'])
  })
  it('draws the right half and the clock for dated, no left half', () => {
    render(<Block state="ready" blockedExternal dated color="#2f5bd8" title="t" label={3} />)
    expect(seen()).toEqual(['sign-right', 'sign-clock'])
  })
  it('draws both halves without the clock for dated with a blocked issue', () => {
    render(<Block state="ready" blockedIssue dated color="#2f5bd8" title="t" label={3} />)
    expect(seen()).toEqual(['sign-left', 'sign-right'])
  })
  it('draws no clock with clock={false}, also when dated', () => {
    render(<Block state="ready" blockedExternal dated clock={false} color="#2f5bd8" title="t" label={3} />)
    expect(seen()).toEqual(['sign-right'])
  })
  it('draws the halves as vector lines that stretch with the block', () => {
    render(<Block state="ready" blockedIssue color="#2f5bd8" title="t" />)
    const svg = screen.getByTestId('sign-left')
    expect(svg.getAttribute('preserveAspectRatio')).toBe('none')
    const lines = svg.querySelectorAll('line')
    expect(lines).toHaveLength(2)
    lines.forEach((l) => expect(l.getAttribute('vector-effect')).toBe('non-scaling-stroke'))
  })
  it.each([{}, { blockedIssue: true }, { blockedExternal: true, dated: true }])('shows nothing on needs_action (%o)', (flags) => {
    render(<Block state="needs_action" {...flags} color="#2f5bd8" title="t" label={3} />)
    expect(seen()).toEqual([])
  })
  it('keeps the signs light on the light surface of needs_session only', () => {
    render(<Block state="needs_session" blockedIssue blockedExternal dated={false} color="#2f5bd8" title="t" />)
    for (const id of ['sign-left', 'sign-right']) expect(screen.getByTestId(id).getAttribute('class')).toContain('scheme-light')
    cleanup()
    render(<Block state="needs_session" blockedExternal dated color="#2f5bd8" title="t" />)
    expect(screen.getByTestId('sign-clock').getAttribute('class')).toContain('scheme-light')
    cleanup()
    render(<Block state="ready" blockedIssue blockedExternal color="#2f5bd8" title="t" />)
    for (const id of ['sign-left', 'sign-right']) expect(screen.getByTestId(id).getAttribute('class')).not.toContain('scheme-light')
  })
  it('compact: dated alone shows only the clock', () => {
    render(<Block state="ready" blockedExternal dated compact color="#2f5bd8" title="t" />)
    expect(seen()).toEqual(['sign-clock'])
  })
  it('compact: dated with a blocked issue shows both halves without the clock', () => {
    render(<Block state="ready" blockedIssue dated compact color="#2f5bd8" title="t" />)
    expect(seen()).toEqual(['sign-left', 'sign-right'])
  })
  it('compact: dated without the clock still draws the right half', () => {
    render(<Block state="ready" blockedExternal dated compact clock={false} color="#2f5bd8" title="t" />)
    expect(seen()).toEqual(['sign-right'])
  })
  it('compact: other signs stay halves', () => {
    render(<Block state="ready" blockedIssue compact color="#2f5bd8" title="t" />)
    expect(seen()).toEqual(['sign-left'])
  })
  it('compact: needs_action with dated shows nothing', () => {
    render(<Block state="needs_action" blockedExternal dated compact color="#2f5bd8" title="t" />)
    expect(seen()).toEqual([])
  })
})
