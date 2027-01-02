import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Toolbar } from './Toolbar'

afterEach(cleanup)

type Extra = {
  hasController?: boolean
  onHighlight?: () => void
  search?: string
  onSearch?: (v: string) => void
  onSearchEscape?: (e: unknown) => void
}

function renderToolbar(view: 'deps' | 'milestones' | 'status', extra: Extra = {}) {
  render(
    <Toolbar
      view={view}
      onView={vi.fn()}
      counts={{ deps: 1, milestones: 2, status: 4 }}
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
      blockOrder="state"
      onBlockOrder={vi.fn()}
      depsOrder="prio"
      onDepsOrder={vi.fn()}
      highlight={null}
      onHighlight={extra.onHighlight ?? vi.fn()}
      hasController={extra.hasController ?? false}
      waitsSelected={new Set(['none', 'issue', 'external', 'dated'])}
      onToggleWaits={vi.fn()}
      onAllWaits={vi.fn()}
      search={extra.search ?? ''}
      onSearch={extra.onSearch ?? vi.fn()}
      onSearchEscape={extra.onSearchEscape ?? vi.fn()}
    />,
  )
}

describe('Toolbar legend', () => {
  it('underlines no word in the legend and draws needs action with a dot', () => {
    renderToolbar('deps')
    for (const li of Array.from(screen.getAllByTestId('legend-state'))) {
      for (const el of Array.from(li.querySelectorAll('span'))) expect(el.className).not.toContain('underline')
    }
    const action = screen.getAllByTestId('legend-block').find((b) => b.getAttribute('data-state') === 'needs_action')!
    expect(within(action).getByTestId('human-dot')).toBeTruthy()
  })

  const legend = () => within(screen.getByRole('list', { name: 'Legend' }))
  const names = () => legend().getAllByRole('button').map((b) => b.getAttribute('aria-label'))
  const ALL = ['needs session', 'to do', 'active', 'needs action', 'done', 'blocked by issue', 'blocked external', 'dated']
  const signs = (id: string) => ['sign-left', 'sign-right', 'sign-clock'].filter((t) => within(legend().getByTestId(id)).queryByTestId(t) !== null)

  // Blockades can lie on every state, so they stand apart behind a line, each with its own halves.
  it('sets the blockades apart behind a line and draws each with its own halves', () => {
    renderToolbar('deps')
    const items = legend().getAllByRole('listitem')
    expect(items.map((li) => li.className.split(' ').includes('border-l'))).toEqual([false, false, false, false, false, true, false, false])
    expect(names()).toEqual(ALL)
    expect(signs('legend-blockedIssue')).toEqual(['sign-left'])
    expect(signs('legend-blockedExternal')).toEqual(['sign-right'])
    expect(signs('legend-dated')).toEqual(['sign-right', 'sign-clock'])
    expect(legend().getByTestId('legend-blockedIssue').hasAttribute('data-state')).toBe(false)
  })

  it.each([
    ['blocked by issue', 'blockedIssue'],
    ['blocked external', 'blockedExternal'],
    ['dated', 'dated'],
  ])('highlights %s on a click', (label, key) => {
    const onHighlight = vi.fn()
    renderToolbar('deps', { onHighlight })
    fireEvent.click(screen.getByRole('button', { name: label }))
    expect(onHighlight).toHaveBeenCalledWith(key)
  })
})

describe('Toolbar controller item', () => {
  const legend = () => within(screen.getByRole('list', { name: 'Legend' }))
  const names = () => legend().getAllByRole('button').map((b) => b.getAttribute('aria-label'))
  it('stands last behind its own line, only when an issue lies with the controller', () => {
    renderToolbar('deps')
    expect(names()).not.toContain('with controller')
    expect(legend().getAllByRole('listitem').filter((li) => li.className.split(' ').includes('border-l'))).toHaveLength(1)
    cleanup()
    renderToolbar('deps', { hasController: true })
    expect(names()).toEqual(['needs session', 'to do', 'active', 'needs action', 'done', 'blocked by issue', 'blocked external', 'dated', 'with controller'])
    const items = legend().getAllByRole('listitem')
    expect(items[items.length - 1].className.split(' ')).toContain('border-l')
  })
  it('explains with controller in a tooltip', () => {
    renderToolbar('deps', { hasController: true })
    expect(screen.getByRole('button', { name: 'with controller' }).getAttribute('title')).toBe('The controller is working on this or will start it by itself')
  })
  it('highlights controller on a click', () => {
    const onHighlight = vi.fn()
    renderToolbar('deps', { hasController: true, onHighlight })
    fireEvent.click(screen.getByRole('button', { name: 'with controller' }))
    expect(onHighlight).toHaveBeenCalledWith('controller')
  })
})

describe('Toolbar on the Status view', () => {
  // The columns already name the state, so the legend gives way to a filter on what a card waits on.
  it('shows a Waits filter instead of the legend', () => {
    renderToolbar('status')
    expect(screen.queryByRole('list', { name: 'Legend' })).toBeNull()
    const chips = within(screen.getByRole('group', { name: 'Waits' })).getAllByRole('button')
    expect(chips.map((c) => c.textContent)).toEqual(['not waiting', 'waits on issue', 'waits on external', 'waits until date'])
    expect(chips.every((c) => c.getAttribute('aria-pressed') === 'true')).toBe(true)
  })

  it('keeps the legend and no Waits filter on the other views', () => {
    renderToolbar('deps')
    expect(screen.getByRole('list', { name: 'Legend' })).toBeTruthy()
    expect(screen.queryByRole('group', { name: 'Waits' })).toBeNull()
  })
})

describe('Toolbar on the Milestones view', () => {
  it('offers the order of the blocks there only', () => {
    renderToolbar('milestones')
    const blocks = within(screen.getByRole('group', { name: 'Blocks' })).getAllByRole('button')
    expect(blocks.map((b) => [b.textContent, b.getAttribute('aria-pressed')])).toEqual([['State', 'true'], ['Number', 'false']])
    cleanup()
    renderToolbar('deps')
    expect(screen.queryByRole('group', { name: 'Blocks' })).toBeNull()
  })
})

describe('Toolbar order', () => {
  const before = (a: HTMLElement, b: HTMLElement) => Boolean(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING)

  it('shows Repos, Milestone filter and Sort left to right on Dependencies', () => {
    renderToolbar('deps')
    const repos = screen.getByRole('group', { name: 'Repos' })
    const filter = screen.getByRole('group', { name: 'Milestone filter' })
    const sort = screen.getByRole('group', { name: 'Sort' })
    expect(before(repos, filter)).toBe(true)
    expect(before(filter, sort)).toBe(true)
    // The upper row, right under the view tabs, holds all three.
    const row = screen.getByRole('group', { name: 'View' }).nextElementSibling as HTMLElement
    for (const g of [repos, filter, sort]) expect(row.contains(g)).toBe(true)
  })

  it('shows Repos left of Order on Milestones', () => {
    renderToolbar('milestones')
    expect(before(screen.getByRole('group', { name: 'Repos' }), screen.getByRole('group', { name: 'Order' }))).toBe(true)
    expect(screen.queryByRole('group', { name: 'Milestone filter' })).toBeNull()
  })

  it('keeps the Milestone filter in the lower block on Status', () => {
    renderToolbar('status')
    const repos = screen.getByRole('group', { name: 'Repos' })
    const filter = screen.getByRole('group', { name: 'Milestone filter' })
    expect(before(repos, filter)).toBe(true)
    const row = screen.getByRole('group', { name: 'View' }).nextElementSibling as HTMLElement
    expect(row.contains(repos)).toBe(true)
    expect(row.contains(filter)).toBe(false)
  })
})

describe('Toolbar groups', () => {
  // Three kinds of control, three looks: the reader tells them apart without reading.
  it('shows the view as a tab with an underline, not as a filled pill', () => {
    renderToolbar('deps')
    const on = screen.getByRole('button', { name: /Dependencies/ })
    const off = screen.getByRole('button', { name: /^Milestones/ })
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

describe('Toolbar search', () => {
  const field = () => screen.getByRole('searchbox', { name: 'Search' })

  it.each(['deps', 'milestones', 'status'] as const)('[UI-31] has a text field named Search on %s, not a filter dropdown', (view) => {
    renderToolbar(view, { search: 'abc' })
    expect(field().getAttribute('type')).toBe('search')
    expect((field() as HTMLInputElement).value).toBe('abc')
    expect(screen.queryByRole('button', { name: /^Search/ })).toBeNull()
  })

  it('hands every keystroke to onSearch', () => {
    const onSearch = vi.fn()
    renderToolbar('deps', { onSearch })
    fireEvent.change(field(), { target: { value: '12' } })
    expect(onSearch).toHaveBeenCalledWith('12')
  })

  it('hands Escape to onSearchEscape and leaves the event unhandled itself', () => {
    const onSearchEscape = vi.fn()
    renderToolbar('deps', { search: 'abc', onSearchEscape })
    const notPrevented = fireEvent.keyDown(field(), { key: 'Escape' })
    expect(onSearchEscape).toHaveBeenCalledTimes(1)
    expect(notPrevented).toBe(true)
    fireEvent.keyDown(field(), { key: 'a' })
    expect(onSearchEscape).toHaveBeenCalledTimes(1)
  })
})
