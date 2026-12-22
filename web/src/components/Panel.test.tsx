import { cleanup, render, screen } from '@testing-library/react'
import { Inbox } from 'lucide-react'
import { afterEach, describe, expect, it } from 'vitest'
import { Panel } from './Panel'

afterEach(cleanup)

function panel(props: { id: string; count?: number; role?: 'error' | 'think' }) {
  render(
    <Panel title="Questions" icon={Inbox} error={null} loading={false} {...props}>
      <a href="#x">item</a>
    </Panel>,
  )
  return screen.getByRole('region', { name: 'Questions' })
}

describe('Panel', () => {
  it('sets the meaning on its card', () => {
    expect(panel({ id: 'needs-action', count: 2 }).getAttribute('data-panel-role')).toBe('act')
  })

  it('is neutral when empty or without a count', () => {
    expect(panel({ id: 'needs-action', count: 0 }).getAttribute('data-panel-role')).toBe('neutral')
    cleanup()
    expect(panel({ id: 'needs-action' }).getAttribute('data-panel-role')).toBe('neutral')
  })

  it('lets the role override win for the attribute', () => {
    expect(panel({ id: 'needs-action', count: 2, role: 'error' }).getAttribute('data-panel-role')).toBe('error')
  })

  it('has no ring or border', () => {
    const cls = panel({ id: 'needs-action', count: 2 }).className
    expect(cls).not.toMatch(/\bring-1\b/)
    expect(cls).not.toMatch(/\bborder\b/)
  })
})
