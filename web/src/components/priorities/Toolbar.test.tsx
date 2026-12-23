import { cleanup, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Toolbar } from './Toolbar'

afterEach(cleanup)

function renderToolbar(view: 'deps' | 'milestones' | 'backlog' | 'status') {
  render(
    <Toolbar
      view={view}
      onView={vi.fn()}
      counts={{ deps: 1, milestones: 2, backlog: 3, status: 4 }}
      repos={['o/a']}
      selected={new Set(['o/a'])}
      onToggleRepo={vi.fn()}
      onAllRepos={vi.fn()}
      milestoneChips={[]}
      milestoneSelected={new Set()}
      onToggleMilestone={vi.fn()}
      onAllMilestones={vi.fn()}
      msOrder="computed"
      onMsOrder={vi.fn()}
      depsOrder="prio"
      onDepsOrder={vi.fn()}
      highlight={null}
      onHighlight={vi.fn()}
    />,
  )
}

describe('Toolbar legend', () => {
  it('marks the human-turn states in the act colour', () => {
    renderToolbar('deps')
    const marked = document.querySelectorAll('[data-underlined]')
    expect(marked.length).toBeGreaterThan(0)
    for (const m of Array.from(marked)) expect(m.className).toContain('decoration-act-mark')
  })

  // Blocked can lie on every state, so it stands apart and its cross is on no state's shape.
  it('sets blocked apart behind a line, as a cross on an empty shape with a thin border', () => {
    renderToolbar('deps')
    const items = within(screen.getByRole('list', { name: 'Legend' })).getAllByRole('listitem')
    expect(items.map((li) => li.className.split(' ').includes('border-l'))).toEqual([false, false, false, false, false, true])
    expect(items.map((li) => li.querySelector('svg') !== null)).toEqual([false, false, false, false, false, true])
    const swatch = within(items[5]).getByTestId('legend-blocked')
    expect(swatch.hasAttribute('data-state')).toBe(false)
    expect(swatch.className.split(' ')).toEqual(expect.arrayContaining(['bg-surface', 'border', 'border-outline']))
  })
})

describe('Toolbar groups', () => {
  // Three kinds of control, three looks: the reader tells them apart without reading.
  it('shows the view as a tab with an underline, not as a filled pill', () => {
    renderToolbar('deps')
    const on = screen.getByRole('button', { name: /Dependencies/ })
    const off = screen.getByRole('button', { name: /Backlog/ })
    expect(on.className).toContain('border-primary')
    expect(on.className).toContain('font-semibold')
    expect(on.className).not.toContain('bg-primary')
    expect(off.className).toContain('border-transparent')
    expect(off.className).toContain('hover:')
  })

  it('shows the sort order as a filled segment in an outlined track, under a visible name', () => {
    renderToolbar('deps')
    const group = screen.getByRole('group', { name: 'Sort' })
    expect(group.className).toContain('border-outline')
    expect(screen.getByText('Sort').id).toBe(group.getAttribute('aria-labelledby'))
    expect(within(group).getByRole('button', { name: 'Prio-weight' }).className).toContain('bg-primary')
    expect(within(group).getByRole('button', { name: 'Weight' }).className).not.toContain('bg-primary')
  })

  it('shows a repo as a filter chip with a check, not as a filled pill', () => {
    renderToolbar('deps')
    const group = screen.getByRole('group', { name: 'Repos' })
    const chip = within(group).getByRole('button', { name: 'o/a' })
    expect(chip.getAttribute('aria-pressed')).toBe('true')
    expect(chip.className).toContain('rounded-md')
    expect(chip.className).not.toContain('bg-primary')
    expect(chip.querySelector('svg')).not.toBeNull()
  })
})
