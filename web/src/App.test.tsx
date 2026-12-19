import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { newQueryClient } from '@/lib/queries'
import App from './App'

const state = vi.hoisted(() => ({ prioritiesBroken: false }))

vi.mock('@/components/priorities/PrioritiesTab', () => ({
  PrioritiesTab: () => {
    if (state.prioritiesBroken) {
      throw new Error('priorities kapot')
    }
    return <p>priorities ok</p>
  },
}))

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  state.prioritiesBroken = false
  window.location.hash = ''
})

describe('App', () => {
  it('shows the blocks in the order of the page design', () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise<Response>(() => {})))
    const client = newQueryClient()
    const { container } = render(
      <QueryClientProvider client={client}>
        <App />
      </QueryClientProvider>,
    )

    const ids = Array.from(container.querySelectorAll('[role="region"][id]')).map((r) => r.id)
    expect(ids).toEqual(['usage', 'questions', 'returned', 'running', 'parked', 'queue', 'night', 'cleanup'])
    client.clear()
  })

  it('renders TelemetryTab on the Telemetry tab', () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise<Response>(() => {})))
    window.location.hash = '#telemetry'
    const client = newQueryClient()
    const { getByRole } = render(
      <QueryClientProvider client={client}>
        <App />
      </QueryClientProvider>,
    )
    expect(getByRole('heading', { name: 'Telemetry' })).toBeTruthy()
    for (const name of ['Components', 'Timeline', 'Trajectories', 'Coverage']) {
      expect(getByRole('region', { name })).toBeTruthy()
    }
    window.location.hash = ''
    client.clear()
  })

  it('renders LevelsTab and not TelemetryTab on the Levels tab', () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise<Response>(() => {})))
    window.location.hash = '#levels'
    const client = newQueryClient()
    const { getByRole, queryByRole } = render(
      <QueryClientProvider client={client}>
        <App />
      </QueryClientProvider>,
    )
    expect(getByRole('heading', { name: 'Levels' })).toBeTruthy()
    expect(queryByRole('heading', { name: 'Telemetry' })).toBeNull()
    client.clear()
  })

  it('keeps the tab bar and other tabs when one tab throws', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise<Response>(() => {})))
    state.prioritiesBroken = true
    window.location.hash = '#priorities'
    const client = newQueryClient()
    const { getByRole, queryByRole } = render(
      <QueryClientProvider client={client}>
        <App />
      </QueryClientProvider>,
    )
    expect(getByRole('alert').textContent).toContain('priorities kapot')
    const telemetryTab = getByRole('tab', { name: 'Telemetry' })
    expect(telemetryTab).toBeTruthy()
    fireEvent.click(telemetryTab)
    expect(getByRole('heading', { name: 'Telemetry' })).toBeTruthy()
    expect(queryByRole('alert')).toBeNull()
    client.clear()
  })

  it('retries the tab after switching away and back', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => new Promise<Response>(() => {})))
    state.prioritiesBroken = true
    window.location.hash = '#priorities'
    const client = newQueryClient()
    const { getByRole, getByText, queryByRole } = render(
      <QueryClientProvider client={client}>
        <App />
      </QueryClientProvider>,
    )
    expect(getByRole('alert').textContent).toContain('priorities kapot')
    fireEvent.click(getByRole('tab', { name: 'Telemetry' }))
    state.prioritiesBroken = false
    fireEvent.click(getByRole('tab', { name: 'Priorities' }))
    expect(queryByRole('alert')).toBeNull()
    expect(getByText('priorities ok')).toBeTruthy()
    client.clear()
  })
})
