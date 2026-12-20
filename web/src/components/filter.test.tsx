import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { MultiFilter } from './filter'

afterEach(cleanup)

const opts = (n: number) => Array.from({ length: n }, (_, i) => ({ key: `k${i + 1}`, label: `Option ${i + 1}` }))

function renderFilter(n: number, selected: string[]) {
  const handlers = { onToggle: vi.fn(), onSelectAll: vi.fn(), onSelectNone: vi.fn() }
  render(<MultiFilter label="Milestone filter" options={opts(n)} selected={new Set(selected)} {...handlers} />)
  return handlers
}

describe('MultiFilter [UI-31]', () => {
  it('[UI-31] shows five options as a row of filter chips, without a dropdown', () => {
    renderFilter(5, ['k1'])
    const group = screen.getByRole('group', { name: 'Milestone filter' })
    expect(within(group).getAllByRole('button')).toHaveLength(5)
    expect(within(group).getByRole('button', { name: 'Option 1' }).getAttribute('aria-pressed')).toBe('true')
    expect(screen.queryByRole('button', { name: /^Milestone filter/ })).toBeNull()
  })

  it('[UI-31] shows six options as one dropdown trigger that names the filter and the count', () => {
    renderFilter(6, ['k1', 'k2'])
    expect(screen.queryByRole('group', { name: 'Milestone filter' })).toBeNull()
    const trigger = screen.getByRole('button', { name: 'Milestone filter 2 of 6' })
    expect(trigger.getAttribute('aria-haspopup')).toBe('menu')
  })

  it('opens a menu with Select all, Select none and a checkbox per option', async () => {
    renderFilter(6, ['k1', 'k2'])
    fireEvent.click(screen.getByRole('button', { name: /^Milestone filter/ }))
    const menu = await screen.findByRole('menu')
    expect(within(menu).getByRole('menuitem', { name: 'Select all' })).toBeTruthy()
    expect(within(menu).getByRole('menuitem', { name: 'Select none' })).toBeTruthy()
    const boxes = within(menu).getAllByRole('menuitemcheckbox')
    expect(boxes.map((b) => b.textContent)).toEqual(['Option 1', 'Option 2', 'Option 3', 'Option 4', 'Option 5', 'Option 6'])
    expect(boxes.map((b) => b.getAttribute('aria-checked'))).toEqual(['true', 'true', 'false', 'false', 'false', 'false'])
  })

  it('a checkbox toggles its own option and Select all / Select none reach their handler, the menu stays open', async () => {
    const h = renderFilter(6, ['k1', 'k2'])
    fireEvent.click(screen.getByRole('button', { name: /^Milestone filter/ }))
    const menu = await screen.findByRole('menu')
    fireEvent.click(within(menu).getByRole('menuitemcheckbox', { name: 'Option 3' }))
    expect(h.onToggle).toHaveBeenCalledExactlyOnceWith('k3')
    fireEvent.click(within(menu).getByRole('menuitem', { name: 'Select none' }))
    expect(h.onSelectNone).toHaveBeenCalledOnce()
    fireEvent.click(within(menu).getByRole('menuitem', { name: 'Select all' }))
    expect(h.onSelectAll).toHaveBeenCalledOnce()
    expect(screen.getByRole('menu')).toBeTruthy()
  })

  it('disables Select all when every option is on and Select none when none is', async () => {
    renderFilter(6, ['k1', 'k2', 'k3', 'k4', 'k5', 'k6'])
    fireEvent.click(screen.getByRole('button', { name: 'Milestone filter All (6)' }))
    const menu = await screen.findByRole('menu')
    expect(within(menu).getByRole('menuitem', { name: 'Select all' }).getAttribute('aria-disabled')).toBe('true')
    expect(within(menu).getByRole('menuitem', { name: 'Select none' }).getAttribute('aria-disabled')).not.toBe('true')
  })

  it('says None on the trigger and disables Select none when no option is on', async () => {
    renderFilter(6, [])
    fireEvent.click(screen.getByRole('button', { name: 'Milestone filter None' }))
    const menu = await screen.findByRole('menu')
    expect(within(menu).getByRole('menuitem', { name: 'Select none' }).getAttribute('aria-disabled')).toBe('true')
  })
})
