import { cleanup, render, screen } from '@testing-library/react'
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
      legend={[]}
      milestoneChips={[]}
      milestoneSelected={new Set()}
      onToggleMilestone={vi.fn()}
      msOrder="computed"
      onMsOrder={vi.fn()}
      depsOrder="prio"
      onDepsOrder={vi.fn()}
    />,
  )
}

describe('Toolbar segments', () => {
  it('shows the active option as primary and the others tonal', () => {
    renderToolbar('deps')
    const on = screen.getByRole('button', { name: /Dependencies/ })
    const off = screen.getByRole('button', { name: /Backlog/ })
    expect(on.className).toContain('bg-primary')
    expect(on.className).toContain('text-on-primary')
    expect(off.className).toContain('bg-surface-container-high')
    expect(off.className).toContain('hover:')
    expect(off.className).not.toContain('bg-primary')
    expect(on.parentElement?.className).not.toMatch(/lh-navy/)
  })

  it('does the same in the sort group and the repo chips', () => {
    renderToolbar('deps')
    expect(screen.getByRole('button', { name: 'Prio-weight' }).className).toContain('bg-primary')
    expect(screen.getByRole('button', { name: 'Weight' }).className).toContain('bg-surface-container-high')
    expect(screen.getByRole('button', { name: 'o/a' }).className).toContain('bg-primary')
  })
})
