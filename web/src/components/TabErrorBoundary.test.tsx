import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { TabErrorBoundary } from './TabErrorBoundary'

function Bomb({ message }: { message?: string }): never {
  throw new Error(message)
}

function Thrower({ value }: { value: unknown }): never {
  throw value
}

beforeEach(() => {
  vi.spyOn(console, 'error').mockImplementation(() => {})
})

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('TabErrorBoundary', () => {
  it('shows the error message with a reload hint when a child throws', () => {
    render(
      <TabErrorBoundary>
        <Bomb message="kapot" />
      </TabErrorBoundary>,
    )
    const alert = screen.getByRole('alert')
    expect(alert.textContent).toContain('kapot')
    expect(alert.textContent).toMatch(/reload/i)
    expect(alert.textContent).toContain('console')
  })

  it('renders children untouched when nothing throws', () => {
    render(
      <TabErrorBoundary>
        <p>ok</p>
      </TabErrorBoundary>,
    )
    expect(screen.getByText('ok')).toBeTruthy()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('shows a readable message for a non-Error throw', () => {
    render(
      <TabErrorBoundary>
        <Thrower value="tekst" />
      </TabErrorBoundary>,
    )
    expect(screen.getByRole('alert').textContent).toContain('tekst')
  })

  it('shows a readable message for throw null', () => {
    render(
      <TabErrorBoundary>
        <Thrower value={null} />
      </TabErrorBoundary>,
    )
    expect(screen.getByRole('alert')).toBeTruthy()
  })

  it('shows a fallback message when the thrown value cannot be stringified', () => {
    render(
      <TabErrorBoundary>
        <Thrower value={Object.create(null)} />
      </TabErrorBoundary>,
    )
    expect(screen.getByRole('alert').textContent).toContain('Unknown error')
  })

  it('retries after remount', () => {
    const { rerender } = render(
      <TabErrorBoundary key="a">
        <Bomb message="kapot" />
      </TabErrorBoundary>,
    )
    expect(screen.getByRole('alert')).toBeTruthy()
    rerender(
      <TabErrorBoundary key="b">
        <p>ok</p>
      </TabErrorBoundary>,
    )
    expect(screen.queryByRole('alert')).toBeNull()
    expect(screen.getByText('ok')).toBeTruthy()
  })
})
